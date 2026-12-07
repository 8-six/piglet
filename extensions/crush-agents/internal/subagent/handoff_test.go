package subagent_test

import (
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/permission"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/subagent"
)

func TestHandoffRoundTrip(t *testing.T) {
	dir := t.TempDir()
	h := subagent.Handoff{
		RunID: "explore-2", Mode: "explore", Depth: 1,
		Policy: permission.Policy{Rules: []permission.Rule{{Tool: "bash", Pattern: "git push*", Action: permission.Ask}}},
	}

	err := subagent.WriteHandoff(dir, "sess-1", h)
	if err != nil {
		t.Fatal(err)
	}

	got, ok, err := subagent.ReadHandoff(dir, "sess-1")
	if err != nil || !ok || got.RunID != "explore-2" || got.Depth != 1 {
		t.Fatalf("%+v %v %v", got, ok, err)
	}

	d := got.Policy.Evaluate("bash", map[string]any{"command": "git push -f"})
	if d.Action.Unattended() != permission.Deny {
		t.Errorf("ask should be deny in a child: %s", d.Action)
	}

	if _, ok, _ := subagent.ReadHandoff(dir, "other"); ok {
		t.Error("unknown session reported as a child")
	}

	if _, ok, _ := subagent.ReadHandoff(dir, "../escape"); ok {
		t.Error("path traversal accepted")
	}

	subagent.RemoveHandoff(dir, "sess-1")

	if _, ok, _ := subagent.ReadHandoff(dir, "sess-1"); ok {
		t.Error("handoff not removed")
	}
}
