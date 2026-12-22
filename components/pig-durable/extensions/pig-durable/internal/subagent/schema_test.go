package subagent

import (
	"strings"
	"testing"

	"github.com/8-six/truffle/extensions/pig-durable/internal/mode"
)

func TestAgentSchema_WorktreeOnlyWhenEnabled(t *testing.T) {
	has := func(schema map[string]any) bool {
		props, _ := schema["properties"].(map[string]any)

		return props["worktree"] != nil
	}

	if !has(AgentSchema(true)) || has(AgentSchema(false)) {
		t.Error("the worktree property is wrong")
	}

	modes := []mode.Mode{{Name: "explore", Description: "looks"}}
	if d := AgentDescription(modes, true); !strings.Contains(d, "- explore: looks") || !strings.Contains(d, "worktree") {
		t.Errorf("description = %q", d)
	}

	if strings.Contains(AgentDescription(nil, false), "worktree") {
		t.Error("worktrees are offered while disabled")
	}
}

func TestToolSchemas_RequireTheID(t *testing.T) {
	for _, schema := range []map[string]any{SteerSchema(), StopSchema()} {
		required, _ := schema["required"].([]any)
		if len(required) == 0 || required[0] != "id" {
			t.Errorf("schema = %v", schema)
		}
	}

	if ResultSchema()["required"] != nil || len(ToolNames) != 4 {
		t.Error("the listing call needs no id")
	}
}
