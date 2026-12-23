package background

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/8-six/piglin/extensions/pig-kit/appdir"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-durable/internal/background/settings"
	"github.com/8-six/piglin/extensions/pig-durable/internal/jobs"
	"github.com/8-six/piglin/extensions/pig-durable/internal/journal"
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
func bashTool(m *Module) sdk.ToolDefinition {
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
	tool.Execute = func(ctx sdk.Context, params map[string]any) (any, error) {
		if m.isChild(ctx) {
			return childBash(ctx, params)
		}

		return runBash(ctx, params, m)
	}

	return tool
}

var errChildBackground = errors.New("a subagent cannot start background jobs; run the command in the foreground")

// childBash uses PiG's bash in subagents: their jobs would end with them, unread.
func childBash(ctx sdk.Context, params map[string]any) (any, error) {
	if backgroundRequested(params) {
		return nil, errChildBackground
	}

	builtin, err := sdk.CreateBashToolDefinition(ctx.Cwd(), nil)
	if err != nil {
		return nil, fmt.Errorf("create bash: %w", err)
	}

	return builtin.Execute(ctx, params)
}

// runBash starts the command as a job and follows it in the foreground, or returns at once for a background call.
func runBash(ctx sdk.Context, params map[string]any, m *Module) (any, error) {
	r := m.jobs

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
	logDir := filepath.Join(logRoot(dir), hex.EncodeToString(key[:16]))

	background := backgroundRequested(params)

	prefix, shell := userShell(ctx, dir)

	job, err := r.Start(logDir, ctx.Cwd(), prefix+command, background, shell)
	if err != nil {
		return nil, fmt.Errorf("start bash: %w", err)
	}

	remember(job, command)

	if background {
		m.record(ctx, job, command, journal.StatusRunning)
	}

	m.watchCompletion(ctx, job, command)

	if background {
		publishJobs(ctx, r)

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

// finished is the result of a foreground job.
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

// result is the tool result of a finished foreground job. A non-zero exit fails the call, as in Pi.
func result(job *jobs.Job) (string, error) {
	tail, err := jobs.Tail(job.LogPath, foregroundReadSize)
	if err != nil {
		return "", err
	}

	text := finished(job, sdk.TruncateTail(tail, sdk.TruncationOptions{}))
	if job.Snapshot().ExitCode != 0 {
		return "", &commandError{text: text}
	}

	return text, nil
}

// commandError is a failed foreground command: output and exit code.
type commandError struct{ text string }

func (e *commandError) Error() string { return e.text }

// follow waits for a foreground job.
func follow(ctx sdk.Context, job *jobs.Job, timeout time.Duration, hasUI bool) (string, error) { //nolint:revive
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-job.Promoted():
			return started(job), nil
		case <-job.Done():
			return result(job)
		case <-ctx.Done():
			job.Stop(stopGrace)

			return "", stopped(job, errCancelled)
		case <-timer.C:
			if hasUI {
				job.Promote()

				return started(job), nil
			}

			job.Stop(stopGrace)

			return "", stopped(job, errTimeout)
		case <-ticker.C:
			tail, err := jobs.Tail(job.LogPath, foregroundReadSize)
			if err == nil {
				// Progress updates are best effort.
				_ = ctx.OnUpdate(sdk.TruncateTail(tail, sdk.TruncationOptions{}).Content)
			}
		}
	}
}

// stopped is the error of a command cut short: what it printed still reaches the model.
func stopped(job *jobs.Job, cause error) error {
	tail, err := jobs.Tail(job.LogPath, foregroundReadSize)
	if err != nil || strings.TrimSpace(tail) == "" {
		return cause
	}

	return fmt.Errorf("%w\n\n%s\n\nLog: %s", cause, sdk.TruncateTail(tail, sdk.TruncationOptions{}).Content, job.LogPath)
}

// userShell applies what PiG's bash tool does with its settings: shellCommandPrefix, returned as a leading line,
// shellPath and the managed binaries on PATH.
func userShell(ctx sdk.Context, agentDir string) (prefix string, shell jobs.Shell) {
	options, err := ctx.GetSettings()
	if err != nil {
		options = nil // the plain shell
	}

	if p, ok := options["shellCommandPrefix"].(string); ok && p != "" {
		prefix = p + "\n"
	}

	path, _ := options["shellPath"].(string)

	config, err := sdk.GetShellConfig(path)
	if err == nil && config.CommandTransport != "stdin" {
		shell.Path, shell.Args = config.Shell, config.Args
	} else if path != "" {
		shell.Path, shell.Args = path, []string{"-c"} // a missing shell fails the start, as in PiG
	}

	bin := appdir.Data(agentDir, "bin")
	shell.Env = []string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH")}

	return prefix, shell
}

// backgroundRequested reports whether the call asked for a background job.
func backgroundRequested(params map[string]any) bool {
	background, ok := params["background"].(bool)

	return ok && background
}
