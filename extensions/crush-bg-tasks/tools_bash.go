package crushbash

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-bg-tasks/internal/jobs"
	"github.com/8-six/pig-crush/extensions/crush-bg-tasks/internal/settings"
)

const (
	bashName           = "bash"
	tailSize           = 32 << 10
	foregroundReadSize = 2 * sdk.DefaultMaxBytes
	commandKey         = "command"
	schemaType         = "type"
	stringType         = "string"
	numberType         = "number"
)

var (
	errCommand   = errors.New("bash requires command")
	errCancelled = errors.New("bash cancelled")
	errTimeout   = errors.New("bash timed out")
)

// bashTool is the built-in bash tool with a background flag, run through the job registry r.
func bashTool(r *jobs.Registry) sdk.ToolDefinition {
	builtin, err := sdk.CreateBashToolDefinition("", nil)

	var tool sdk.ToolDefinition
	if err == nil {
		tool = builtin.ToolDefinition
	} else {
		tool = sdk.ToolDefinition{
			Name: bashName, Label: bashName, Description: "Run a shell command.",
			Parameters: sdk.Schema{schemaType: "object", "properties": map[string]any{
				commandKey: map[string]any{schemaType: stringType}, "timeout": map[string]any{schemaType: numberType},
			}, "required": []string{commandKey}},
		}
	}

	props, ok := tool.Parameters["properties"].(map[string]any)
	if !ok {
		props = map[string]any{
			commandKey: map[string]any{schemaType: stringType}, "timeout": map[string]any{schemaType: numberType},
		}
		tool.Parameters["properties"] = props
	}

	props["background"] = map[string]any{
		schemaType: "boolean", "description": "Start the command in the background.",
	}
	tool.Execute = func(ctx sdk.Context, params map[string]any) (any, error) { return runBash(ctx, params, r) }

	return tool
}

// runBash starts the command as a job and follows it in the foreground, or returns at once for a background call.
func runBash(ctx sdk.Context, params map[string]any, r *jobs.Registry) (any, error) {
	command, ok := params[commandKey].(string)
	if !ok || command == "" {
		return nil, errCommand
	}

	dir, err := sdk.AgentDir()
	if err != nil {
		return nil, fmt.Errorf("find agent directory: %w", err)
	}

	cfg := settings.Load(dir, ctx.Cwd())
	r.SetKeep(cfg.KeepFinished)

	session, err := ctx.GetSessionID()
	if err != nil {
		return nil, fmt.Errorf("find session ID: %w", err)
	}

	key := sha256.Sum256([]byte(session))
	logDir := filepath.Join(dir, "pig-crush", "bash", hex.EncodeToString(key[:16]))

	background := backgroundRequested(params)

	job, err := r.Start(logDir, ctx.Cwd(), command, background)
	if err != nil {
		return nil, fmt.Errorf("start bash: %w", err)
	}

	watchCompletion(ctx, job)

	if background {
		return started(job), nil
	}

	timeout := time.Duration(cfg.ForegroundTimeout) * time.Second
	promote := ctx.HasUI()

	if seconds, ok := params["timeout"].(float64); ok && seconds > 0 &&
		time.Duration(seconds*float64(time.Second)) < timeout {
		timeout = time.Duration(seconds * float64(time.Second))
		promote = false
	}

	return follow(ctx, job, timeout, promote)
}

// finished is the result of a foreground job. A clean one holds only the command output, matching the built-in bash
// tool.
func finished(job *jobs.Job, output sdk.TruncationResult) string {
	text := output.Content
	if strings.TrimSpace(text) == "" {
		text = "(no output)"
	}

	if output.Truncated {
		text += fmt.Sprintf("\n\n[Output truncated. Log: %s]", job.LogPath)
	}

	if code := job.Snapshot().ExitCode; code != 0 {
		text += fmt.Sprintf("\n\nCommand exited with code %d", code)
	}

	return text
}

// started is the result of a job that runs in the background.
func started(job *jobs.Job) string {
	return fmt.Sprintf("Started background job %s. Log: %s", job.ID, job.LogPath)
}

// follow waits for a foreground job. A timeout promotes it to the background when the host has a UI and stops it
// otherwise; cancelling the call stops it.
//
//nolint:revive // The caller's UI capability determines the timeout outcome.
func follow(ctx sdk.Context, job *jobs.Job, timeout time.Duration, hasUI bool) (string, error) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-job.Promoted():
			return started(job), nil
		case <-job.Done():
			tail, err := jobs.Tail(job.LogPath, foregroundReadSize)
			if err != nil {
				return "", err
			}

			return finished(job, sdk.TruncateTail(tail, sdk.TruncationOptions{})), nil
		case <-ctx.Done():
			job.Stop(stopGrace)

			return "", errCancelled
		case <-timer.C:
			if hasUI {
				job.Promote()

				return started(job), nil
			}

			job.Stop(stopGrace)

			return "", errTimeout
		case <-ticker.C:
			tail, err := jobs.Tail(job.LogPath, foregroundReadSize)
			if err == nil {
				// Progress updates are best effort.
				_ = ctx.OnUpdate(sdk.TruncateTail(tail, sdk.TruncationOptions{}).Content)
			}
		}
	}
}

// backgroundRequested reports whether the call asked for a background job.
func backgroundRequested(params map[string]any) bool {
	background, ok := params["background"].(bool)

	return ok && background
}
