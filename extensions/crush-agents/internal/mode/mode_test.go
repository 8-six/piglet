package mode_test

import (
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/mode"
)

func TestModeRolesAndKey(t *testing.T) {
	if mode.Key("  PLAN ") != "plan" {
		t.Fatal("lookup key not normalized")
	}

	for _, tc := range []struct {
		role              mode.Role
		primary, subagent bool
	}{{mode.RolePrimary, true, false}, {mode.RoleSubagent, false, true}, {mode.RoleAll, true, true}, {"", false, true}} {
		m := mode.Mode{Role: tc.role}
		if m.Primary() != tc.primary || m.Subagent() != tc.subagent {
			t.Errorf("role %q: %+v", tc.role, m)
		}
	}
}
