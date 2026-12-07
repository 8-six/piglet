package crushagents

import (
	"fmt"
	"strings"
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/subagent"
)

func TestAgentActionValidation(t *testing.T) {
	tool := agentTool(newAgents())

	tests := []struct {
		name   string
		params map[string]any
		want   string
	}{
		{"default run", map[string]any{}, "requires prompt"},
		{"stop", map[string]any{"action": "stop"}, "requires id"},
		{"steer", map[string]any{"action": "steer", "id": "one"}, "requires message"},
		{"wait", map[string]any{"action": "status", "wait": true}, "requires id"},
		{"unknown", map[string]any{"action": "wrong"}, "unknown agent action"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tool.Execute(sdk.Context{}, tt.params)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestAgentToolRoutesActionsToTheSubTools(t *testing.T) {
	tool := agentTool(newAgents())

	if tool.Name != subagent.ToolAgent {
		t.Errorf("name = %q, want %q", tool.Name, subagent.ToolAgent)
	}

	properties, ok := tool.Parameters["properties"].(map[string]any)
	if !ok || properties["action"] == nil || properties["prompt"] == nil {
		t.Errorf("parameters = %v, want action and prompt", tool.Parameters)
	}

	tests := []struct {
		name   string
		params map[string]any
		want   string
	}{
		{"status lists", map[string]any{"action": "status"}, "No subagents in this session."},
		{"stop reaches the manager", map[string]any{"action": "stop", "id": "ghost"}, "stop ghost"},
		{"steer reaches the manager", map[string]any{"action": "steer", "id": "ghost", "message": "hi"}, "steer ghost"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tool.Execute(sdk.Context{}, tt.params)
			text := fmt.Sprint(got, err)

			if !strings.Contains(text, tt.want) {
				t.Errorf("result = %q, want it to contain %q", text, tt.want)
			}
		})
	}
}
