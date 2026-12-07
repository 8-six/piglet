package crushagents

import (
	"errors"
	"fmt"
	"time"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/cast"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/subagent"
)

// statusTool is crush_agent_status: a subagent's status and report, or the list of this session's subagents.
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
