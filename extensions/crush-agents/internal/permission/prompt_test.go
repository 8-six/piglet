package permission_test

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/permission"
)

func TestPermissionPrompt(t *testing.T) {
	got := permission.Title("bash", "git push", `"bash git push*" from settings`)
	if !strings.HasPrefix(got, "Allow bash? git push") {
		t.Errorf("Title = %q", got)
	}

	a := permission.Decision{
		Action: permission.Ask,
		Rule:   &permission.Rule{Tool: "bash", Pattern: "git push*", Source: "settings"},
	}

	b := permission.Decision{
		Action: permission.Ask,
		Rule:   &permission.Rule{Tool: "bash", Pattern: "rm *", Source: "settings"},
	}
	if permission.Grant(a) == permission.Grant(b) || permission.Grant(a) == "" {
		t.Error("different rules share a grant")
	}

	if permission.Grant(permission.Decision{}) != "" {
		t.Error("a decision without a rule has a grant")
	}
}
