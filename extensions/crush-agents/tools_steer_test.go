package crushagents

import (
	"strings"
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/subagent"
)

func TestSteerToolRejectsAnUnknownRun(t *testing.T) {
	tool := steerTool(newAgents())

	if tool.Name != subagent.ToolSteer {
		t.Errorf("name = %q, want %q", tool.Name, subagent.ToolSteer)
	}

	_, err := tool.Execute(sdk.Context{}, map[string]any{"id": "ghost", "message": "hello"})
	if err == nil || !strings.Contains(err.Error(), "steer ghost") {
		t.Errorf("error = %v, want one naming the run", err)
	}
}
