package subagent_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/mode"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/subagent"
)

func TestToolNamesAndSchema(t *testing.T) {
	if subagent.ToolAgent != "agent" || subagent.ToolResult != "crush_agent_status" {
		t.Errorf("tool name = %s", subagent.ToolAgent)
	}

	props := func(worktrees bool) map[string]any {
		props, ok := subagent.AgentSchema(worktrees)["properties"].(map[string]any)
		if !ok {
			t.Fatal("schema properties are not an object")
		}

		return props
	}

	if _, ok := props(true)["worktree"]; !ok {
		t.Error("worktree parameter missing when enabled")
	}

	if _, ok := props(false)["worktree"]; ok {
		t.Error("worktree parameter present when disabled")
	}

	desc := subagent.AgentDescription([]mode.Mode{{Name: "explore", Description: "reads"}}, false)
	if !strings.Contains(desc, "- explore: reads") || strings.Contains(desc, "worktree") {
		t.Errorf("description: %s", desc)
	}
}

func TestSchemaJSONRoundTrip(t *testing.T) {
	schemas := []map[string]any{
		subagent.AgentSchema(true), subagent.ResultSchema(), subagent.SteerSchema(), subagent.StopSchema(),
	}

	for _, schema := range schemas {
		data, err := json.Marshal(schema)
		if err != nil {
			t.Fatal(err)
		}

		var decoded map[string]any

		err = json.Unmarshal(data, &decoded)
		if err != nil {
			t.Fatal(err)
		}

		if !reflect.DeepEqual(decoded, schema) {
			t.Fatalf("schema changed: %s", data)
		}
	}
}
