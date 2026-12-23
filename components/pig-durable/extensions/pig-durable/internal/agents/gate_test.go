package agents

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/8-six/piglin/extensions/pig-durable/internal/permission"
)

// askAbout writes permission rules that ask before a bash call.
func askAbout(t *testing.T, dir string) {
	t.Helper()

	path := permission.Path(dir)

	err := os.MkdirAll(filepath.Dir(path), 0o750)
	if err == nil {
		err = os.WriteFile(path, []byte(`{"enabled":true,"permission":{"bash":"ask"}}`), 0o600)
	}

	if err != nil {
		t.Fatal(err)
	}
}

func callTool(t *testing.T, s served) map[string]any {
	t.Helper()

	res := s.Emit("tool_call", map[string]any{"toolName": bashTool, "input": shellLS()})
	m, _ := res.(map[string]any)

	return m
}

func TestGate_AsksAndRemembersTheSessionGrant(t *testing.T) {
	s := serve(t)
	askAbout(t, s.dir)
	s.Answer("ui.select", map[string]any{"ok": true, "selected": permission.AllowSession})

	for range 2 {
		if res := callTool(t, s); res != nil {
			t.Fatalf("result = %v", res)
		}
	}

	if got := len(s.Called("ui.select")); got != 1 {
		t.Errorf("asked %d times", got)
	}
}

func TestGate_DenialCarriesTheReason(t *testing.T) {
	s := serve(t)
	askAbout(t, s.dir)
	s.Answer("ui.select", map[string]any{"ok": true, "selected": permission.DenyReason})
	s.Answer("ui.input", map[string]any{"ok": true, "text": " use rg "})

	if reason := blockReason(t, callTool(t, s)); !strings.HasSuffix(reason, "call: use rg") {
		t.Errorf("reason = %q", reason)
	}

	s.Answer("ui.select", map[string]any{"ok": false})

	if reason := blockReason(t, callTool(t, s)); !strings.Contains(reason, "Ask them how to proceed") {
		t.Errorf("dismissed = %q", reason)
	}
}

func TestGate_LeavingTheReasonGoesBackToTheChoices(t *testing.T) {
	s := serve(t)
	askAbout(t, s.dir)
	s.Answer("ui.input", map[string]any{"ok": false})

	answers := []string{permission.DenyReason, permission.AllowOnce}
	next := func() any {
		choice := answers[0]
		answers = answers[1:]

		return map[string]any{"ok": true, "selected": choice}
	}
	s.Answer("ui.select", next)

	if res := callTool(t, s); res != nil || len(answers) != 0 {
		t.Errorf("result = %v, %d choices left", res, len(answers))
	}
}

func TestDenyReason_NamesTheRule(t *testing.T) {
	d := permission.Decision{Action: permission.Ask, Rule: &permission.Rule{Tool: "bash", Pattern: "rm *"}}

	if got := unattendedDenyReason("bash", d); !strings.Contains(got, "needs the user's approval") {
		t.Errorf("ask = %q", got)
	}

	d.Rule.Reason = "why"

	if got := denyReason("bash", d); got != "Permission denied for bash: why" {
		t.Errorf("deny = %q", got)
	}

	if ruleText(permission.Decision{}) != "*" || denyAll().Evaluate("", "x", nil).Action != permission.Deny {
		t.Error("defaults are wrong")
	}
}

func TestMainDecision_YoloTurnsAskIntoAllowButKeepsDeny(t *testing.T) {
	base := permission.Config{Enabled: true, Yolo: true, Policy: permission.Policy{Rules: []permission.Rule{
		{Tool: "bash", Action: permission.Ask}, {Tool: "write", Action: permission.Deny},
	}}}

	for tool, want := range map[string]permission.Action{"bash": permission.Allow, "write": permission.Deny} {
		if got := mainDecision(base, nil, "", tool, nil).Action; got != want {
			t.Errorf("yolo %s = %s, want %s", tool, got, want)
		}
	}

	base.Yolo = false

	if got := mainDecision(base, nil, "", "bash", nil).Action; got != permission.Ask {
		t.Errorf("bash = %s, want ask", got)
	}
}
