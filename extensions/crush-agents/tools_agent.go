package crushagents

import (
	"fmt"
	"strings"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/cast"
)

// agentTool dispatches all agent actions through one tool.
func agentTool(a *agents) sdk.ToolDefinition {
	tool := spawnTool(a)
	tool.Description += "\nActions: run (default), status, steer, stop. Status accepts id and wait; " +
		"steer requires id and message; stop requires id."

	const runAction = "run"

	handlers := map[string]sdk.ToolDefinition{
		runAction: spawnTool(a), "status": statusTool(a), "steer": steerTool(a), "stop": stopTool(a),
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
		if action == "status" && cast.As[bool](params["wait"]) {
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
