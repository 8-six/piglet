package agents

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/cast"
	"github.com/8-six/truffle/extensions/pig-durable/internal/mode"
	"github.com/8-six/truffle/extensions/pig-durable/internal/subagent"
)

// agentTool dispatches all agent actions through one tool.
func agentTool(a *agents) sdk.ToolDefinition {
	tool := spawnTool(a)
	tool.Description += "\nActions: run (default), status, steer, stop. Status accepts id and wait; " +
		"steer requires id and message; stop requires id."

	const runAction = "run"

	handlers := map[string]sdk.ToolDefinition{
		runAction: spawnTool(a), actionStatus: statusTool(a), "steer": steerTool(a), "stop": stopTool(a),
	}
	required := map[string][]string{runAction: {"prompt"}, "steer": {"id", "message"}, "stop": {"id"}}
	tool.Execute = func(ctx sdk.Context, params map[string]any) (any, error) {
		action := cast.As[string](params["action"])
		if action == "" {
			action = runAction
		}

		handler, ok := handlers[action]
		if !ok {
			//nolint:err113 // Validation error shown to the model.
			return nil, fmt.Errorf("unknown agent action %q; choose run, status, steer or stop", action)
		}

		keys := required[action]
		if action == actionStatus && cast.As[bool](params["wait"]) {
			keys = []string{"id"}
		}

		for _, key := range keys {
			if strings.TrimSpace(cast.As[string](params[key])) == "" {
				//nolint:err113 // Validation error shown to the model.
				return nil, fmt.Errorf("agent action %s requires %s", action, key)
			}
		}

		return handler.Execute(ctx, params)
	}

	return tool
}

// progressEvery is how often a foreground run streams its progress into the tool's block.
const progressEvery = time.Second

// spawnTool is the run action: start a subagent in one of the subagent modes, in front or in the background.
func spawnTool(a *agents) sdk.ToolDefinition {
	worktrees := a.settingsNow().WorktreesEnabled()

	return sdk.ToolDefinition{
		Name:        subagent.ToolAgent,
		Label:       "Agent",
		Description: subagent.AgentDescription(a.catalogNow().Subagents(), worktrees),
		Parameters:  subagent.AgentSchema(worktrees),
		Execute: func(ctx sdk.Context, params map[string]any) (any, error) {
			a.touch(ctx)

			if !a.settingsNow().WorktreesEnabled() {
				delete(params, "worktree")
			}

			req := subagent.ParseRequest(params)
			if child := a.childOf(ctx); child != nil {
				req.ParentPolicy = child.Policy
			} else {
				base, _, _ := a.baseConfig() // a broken file is reported by the tool_call gate

				var current *mode.Mode
				if m, ok := a.primary.Current(); ok {
					current = &m
				}

				req.ParentPolicy = mainPolicy(base, current)
			}

			run, err := a.manager.Start(ctx, req, a.depth(ctx))
			if err != nil {
				ctx.Notify(err.Error(), "error")

				return nil, fmt.Errorf("start subagent: %w", err)
			}

			snap := run.Snapshot()
			if snap.Background {
				return startedText(run.ID, run.Mode, snap), nil
			}

			if a.follow(ctx, run) {
				return movedText(run.ID, run.Mode), nil
			}

			return subagent.Report(run.Snapshot(), 0), nil
		},
	}
}

// startedText tells the model a background run began.
func startedText(id, modeName string, snap subagent.Snapshot) string {
	text := fmt.Sprintf("Started subagent %s (%s). Its report arrives as a message when it finishes; "+
		"continue with other work and do not poll.", id, modeName)

	if snap.Worktree != nil {
		text += fmt.Sprintf(" It works in %s on branch %s.", snap.Worktree.Path, snap.Worktree.Branch)
	}

	return text
}

// movedText tells the model the user moved a foreground run to the background.
func movedText(id, modeName string) string {
	return fmt.Sprintf("The user moved subagent %s (%s) to the background. Its report arrives as a message when it "+
		"finishes; continue with other work and do not poll.", id, modeName)
}

// follow waits for a foreground run, streaming its progress; a cancelled call stops the run. It reports whether the
// user moved the run to the background, so the call returns before the run ends.
func (a *agents) follow(ctx sdk.Context, run *subagent.Run) bool {
	ticker := time.NewTicker(progressEvery)
	defer ticker.Stop()

	for {
		select {
		case <-run.Wait():
			return false
		case <-run.Moved():
			return true
		case <-ctx.Done():
			_ = a.manager.Stop(run.ID) // the run may have ended already
			<-run.Wait()

			return false
		case <-ticker.C:
			_ = ctx.OnUpdate(subagent.Progress(run.Snapshot(), time.Now())) // progress updates are best effort
		}
	}
}

// statusTool is the status action: a subagent's status and report, or the list of this session's subagents.
func statusTool(a *agents) sdk.ToolDefinition {
	return sdk.ToolDefinition{
		Name:  subagent.ToolResult,
		Label: "Agent status",
		Description: "Get a subagent's status and report, also after it finished. Without id, list this session's " +
			"subagents. wait: true blocks until it finishes; use it only when you have nothing else to do.",
		Parameters: subagent.ResultSchema(),
		Execute: func(ctx sdk.Context, params map[string]any) (any, error) {
			id := cast.As[string](params["id"])
			if id == "" {
				return subagent.List(a.registry.Snapshots(), time.Now()), nil
			}

			run, ok := a.registry.Get(id)
			if !ok {
				return nil, fmt.Errorf("no subagent %q; call %s without id to list them", //nolint:err113 // shown to the model
					id, "agent action=status")
			}

			if cast.As[bool](params["wait"]) {
				select {
				case <-run.Wait():
				case <-ctx.Done():
					return nil, errCancelled
				}
			}

			snap := run.Snapshot()
			if !snap.Status.Finished() {
				return subagent.Progress(snap, time.Now()), nil
			}

			return subagent.Report(run.Fetch(), 0), nil
		},
	}
}

var errCancelled = errors.New("cancelled while waiting")

// steerTool is the steer action: send a message to a running subagent.
func steerTool(a *agents) sdk.ToolDefinition {
	return sdk.ToolDefinition{
		Name:        subagent.ToolSteer,
		Label:       "Agent steer",
		Description: "Send a message to a running subagent; it reads it at its next step.",
		Parameters:  subagent.SteerSchema(),
		Execute: func(_ sdk.Context, params map[string]any) (any, error) {
			id := cast.As[string](params["id"])
			message := cast.As[string](params["message"])

			err := a.manager.Steer(id, message)
			if err != nil {
				return nil, fmt.Errorf("steer %s: %w", id, err)
			}

			return "Sent to " + id + ".", nil
		},
	}
}

// stopTool is the stop action: stop a running subagent.
func stopTool(a *agents) sdk.ToolDefinition {
	return sdk.ToolDefinition{
		Name:        subagent.ToolStop,
		Label:       "Agent stop",
		Description: "Stop a running subagent.",
		Parameters:  subagent.StopSchema(),
		Execute: func(_ sdk.Context, params map[string]any) (any, error) {
			id := cast.As[string](params["id"])

			err := a.manager.Stop(id)
			if err != nil {
				return nil, fmt.Errorf("stop %s: %w", id, err)
			}

			return "Stopping " + id + ".", nil
		},
	}
}
