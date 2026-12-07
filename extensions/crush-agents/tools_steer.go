package crushagents

import (
	"fmt"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/cast"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/subagent"
)

// steerTool is crush_agent_steer: send a message to a running subagent.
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
