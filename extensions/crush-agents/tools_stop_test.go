package crushagents

import (
	"strings"
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/subagent"
)

func TestStopToolRejectsAnUnknownRun(t *testing.T) {
	tool := stopTool(newAgents())

	if tool.Name != subagent.ToolStop {
		t.Errorf("name = %q, want %q", tool.Name, subagent.ToolStop)
	}

	_, err := tool.Execute(sdk.Context{}, map[string]any{"id": "ghost"})
	if err == nil || !strings.Contains(err.Error(), "stop ghost") {
		t.Errorf("error = %v, want one naming the run", err)
	}
}
