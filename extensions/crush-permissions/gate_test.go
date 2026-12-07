package crushpermissions

import (
	"os"
	"path/filepath"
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

func TestTitleShowsControlCharactersInsteadOfSendingThem(t *testing.T) {
	got := Title("bash", "rm x\x1b[2K\x1b[1Gls\necho\u009b", "bash *")

	want := "Allow bash? rm x^[[2K^[[1Gls^Jecho\\u009b (rule bash *)"
	if got != want {
		t.Errorf("Title = %q, want %q", got, want)
	}
}

func TestPolicyIsReadAgainOnlyWhenTheFileChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "permissions.json")
	g := &gate{path: path}

	err := os.WriteFile(path, []byte(`{"enabled": true, "permission": {"bash": "nope"}}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	_, fresh, err := g.policy()
	if err == nil || !fresh {
		t.Fatalf("first read = %v, fresh %v, want the error once", err, fresh)
	}

	_, fresh, err = g.policy()
	if err == nil || fresh {
		t.Errorf("second read = %v, fresh %v, want the cached error, not fresh", err, fresh)
	}

	err = os.WriteFile(path, []byte(`{"enabled": true, "permission": {"bash": "ask"}}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	p, fresh, err := g.policy()
	if err != nil || !fresh || len(p.Rules) != 1 {
		t.Errorf("after the fix = %+v, %v, fresh %v, want the new rule", p, err, fresh)
	}
}
