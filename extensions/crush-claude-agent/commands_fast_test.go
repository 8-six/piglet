package crushclaudeagent

import (
	"strings"
	"testing"
)

func TestFastCommandTurnsFastModeOnOffAndToggles(t *testing.T) {
	a := newApp()
	h := serveApp(t, a)

	steps := []struct {
		args string
		want bool
	}{{"on", true}, {"off", false}, {"", true}, {"", false}}

	for _, step := range steps {
		if resp := h.command(FastCommand, step.args); resp.Error != nil {
			t.Fatalf("/claude-fast %s: %v", step.args, resp.Error.Message)
		}

		if got := a.bridge.FastMode(); got != step.want {
			t.Errorf("after %q fast mode = %t, want %t", step.args, got, step.want)
		}
	}

	notices := h.notices()
	if len(notices) == 0 || notices[len(notices)-1] != "Claude fast mode off" {
		t.Errorf("notices = %v", notices)
	}

	h.command(FastCommand, "on")

	last := h.notices()
	if !strings.HasPrefix(last[len(last)-1], "Claude fast mode on (from the next turn") {
		t.Errorf("notices = %v", last)
	}
}

func TestFastCommandRejectsOtherArguments(t *testing.T) {
	a := newApp()

	resp := serveApp(t, a).command(FastCommand, "maybe")
	if resp.Error == nil || resp.Error.Message != "usage: /claude-fast [on|off]" {
		t.Errorf("response = %+v", resp)
	}

	if a.bridge.FastMode() {
		t.Error("a bad argument turned fast mode on")
	}
}
