package crushagents

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/permission"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/subagent"
)

func TestPermissionGrantsAndChildDenial(t *testing.T) {
	a := newAgents()

	a.grant("one", "rule")

	if !a.granted("one", "rule") || a.granted("two", "rule") || a.granted("one", "") {
		t.Fatal("grant escaped its session")
	}

	result := a.checkChild(&subagent.Handoff{Policy: denyAll()}, "bash", nil)
	blocked, ok := result.(map[string]any)

	reason, reasonOK := blocked["reason"].(string)

	if !ok || !reasonOK || blocked["block"] != any(true) || !strings.Contains(reason, "unreadable handoff") {
		t.Fatalf("denial = %v", result)
	}

	if !strings.Contains(unattendedDenyReason("bash", permission.Decision{Action: permission.Ask}), "approval") {
		t.Fatal("missing approval reason")
	}
}
