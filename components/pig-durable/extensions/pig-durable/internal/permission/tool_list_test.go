package permission

import (
	"slices"
	"testing"
)

func TestToolListPolicy_AllowListLimitsSubagentActions(t *testing.T) {
	if len(ToolListPolicy(nil, nil).Rules) != 0 {
		t.Error("no lists gave rules")
	}

	p := ToolListPolicy([]string{"read", "crush_agent_status"}, nil)

	if got := p.Evaluate("", "agent", map[string]any{"action": "status"}).Action; got != Allow {
		t.Errorf("status = %s", got)
	}

	if got := p.Evaluate("", "agent", map[string]any{"action": "run"}).Action; got != Deny {
		t.Errorf("run = %s", got)
	}

	denied := ToolListPolicy(nil, []string{"agent_spawn"})
	if got := denied.Evaluate("", "agent", map[string]any{"action": "run"}); got.Action != Deny {
		t.Errorf("denied spawn = %+v", got)
	}
}

func TestToolNames_MapLegacyNamesToAgent(t *testing.T) {
	got := ToolNames([]string{"agent_spawn", "read"})
	if !slices.Equal(got, []string{"agent", "read"}) || ToolNames(nil) != nil {
		t.Errorf("names = %v", got)
	}

	if got = ToolListDenyNames([]string{"agent_stop", "bash"}); !slices.Equal(got, []string{"bash"}) {
		t.Errorf("deny names = %v", got)
	}
}
