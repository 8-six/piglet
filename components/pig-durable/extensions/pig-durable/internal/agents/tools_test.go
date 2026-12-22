package agents

import (
	"fmt"
	"strings"
	"testing"

	"github.com/8-six/truffle/extensions/pig-durable/internal/subagent"
)

func TestAgentTool_ValidatesActions(t *testing.T) {
	s := serve(t)

	for _, tt := range []struct {
		params map[string]any
		want   string
	}{
		{map[string]any{"action": "fly"}, "unknown agent action"},
		{map[string]any{}, "requires prompt"},
		{map[string]any{"action": "steer", "id": "x"}, "requires message"},
		{map[string]any{"action": "stop"}, "requires id"},
		{map[string]any{"action": "status", "wait": true}, "requires id"},
		{map[string]any{"action": "status", "id": "x"}, "no subagent"},
		{map[string]any{"action": "stop", "id": "x"}, "stop x"},
		{map[string]any{"action": "steer", "id": "x", "message": "m"}, "steer x"},
		{map[string]any{"prompt": "p", "subagent_type": "nope"}, "unknown subagent_type"},
	} {
		_, failure := s.Tool(subagent.ToolAgent, tt.params)
		if !strings.Contains(failure, tt.want) {
			t.Errorf("%v = %q, want %q", tt.params, failure, tt.want)
		}
	}

	result, failure := s.Tool(subagent.ToolAgent, map[string]any{"action": "status"})
	if failure != "" || !strings.Contains(fmt.Sprint(result), "No subagents in this session.") {
		t.Errorf("list = %v, %q", result, failure)
	}
}

func TestStartedText_NamesTheRun(t *testing.T) {
	if !strings.Contains(startedText("i", "m", subagent.Snapshot{}), "Started subagent i (m)") ||
		!strings.Contains(movedText("i", "m"), "background") {
		t.Error("the texts lose the run")
	}
}
