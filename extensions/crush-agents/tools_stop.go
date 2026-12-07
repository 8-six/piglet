package crushagents

import (
	"fmt"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/cast"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/subagent"
)

// stopTool is crush_agent_stop: stop a running subagent.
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
