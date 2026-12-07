package mode_test

import (
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/mode"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/permission"
)

func TestBuiltins(t *testing.T) {
	byName := map[string]mode.Mode{}

	for _, m := range mode.Builtins() {
		byName[m.Name] = m
	}

	plan, ok := byName["plan"]
	if !ok || !plan.Primary() || plan.Subagent() || plan.Prompt == "" {
		t.Fatalf("plan: %+v", plan)
	}

	if got := plan.Permission.Evaluate("edit", map[string]any{"path": "a.go"}).Action; got != permission.Deny {
		t.Errorf("plan edit: %s", got)
	}

	if got := plan.Permission.Evaluate("bash", map[string]any{"command": "ls"}).Action; got != permission.Ask {
		t.Errorf("plan bash: %s", got)
	}

	checkSubagentBuiltins(t, byName)
}

func checkSubagentBuiltins(t *testing.T, byName map[string]mode.Mode) {
	t.Helper()

	if g, ok := byName["general"]; !ok || g.Primary() || !g.Subagent() {
		t.Errorf("general: %+v", g)
	}

	if e, ok := byName["explore"]; !ok || len(e.Tools) != 4 || !e.Subagent() {
		t.Errorf("explore: %+v", e)
	}

	if len(byName) != 3 {
		t.Errorf("want 3 built-ins, got %d", len(byName))
	}
}
