package crushpermissions

import (
	"strings"
	"testing"
)

func TestTitleCarriesToolSubjectAndRule(t *testing.T) {
	got := Title("bash", "git push", "bash git *")
	if got != "Allow bash? git push (rule bash git *)" {
		t.Errorf("Title = %q", got)
	}

	if !strings.Contains(Title("todo", "", "*"), "(no arguments)") {
		t.Error("an empty subject is not named")
	}
}

func TestDeniedPrefersTheRulesReason(t *testing.T) {
	d := Decision{Rule: &Rule{Tool: "bash", Pattern: "npm *", Action: Deny, Reason: "Use pnpm"}}
	if got := denied("bash", d); !strings.HasSuffix(got, "Use pnpm") {
		t.Errorf("denied = %q", got)
	}

	d.Rule.Reason = ""
	if got := denied("bash", d); !strings.Contains(got, "bash npm *") {
		t.Errorf("denied = %q", got)
	}
}

func TestGrantsLastUntilReset(t *testing.T) {
	g := &gate{}
	g.grant("bash\x00ls")

	if !g.isGranted("bash\x00ls") || g.isGranted("bash\x00rm") {
		t.Fatal("grant does not match its key only")
	}

	g.reset()

	if g.isGranted("bash\x00ls") {
		t.Error("a grant outlived its session")
	}
}

func TestChoicesStartWithAllow(t *testing.T) {
	if c := Choices(); len(c) != 4 || c[0] != AllowOnce {
		t.Errorf("choices = %v", c)
	}
}
