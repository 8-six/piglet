package pigclaudeagent

import (
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-claude-agent/internal/bridge"
)

func testApp(t *testing.T) *app {
	t.Helper()

	dir := t.TempDir()

	return &app{bridge: bridge.New(bridge.Deps{AgentDir: dir}), agentDir: dir, usable: true}
}

func servedCommand(t *testing.T, a *app) *mockPiG {
	t.Helper()

	return startPiG(t, t.TempDir(), func(e *sdk.Extension) {
		e.Command(ClaudeCommand, claudeDescription, claudeCommand(a))
	})
}

func TestClaudeCommand_FastToggles(t *testing.T) {
	a := testApp(t)
	p := servedCommand(t, a)

	for _, tt := range []struct {
		args string
		want bool
	}{{"fast", true}, {"fast", false}, {"fast on", true}, {" fast  off ", false}} {
		if failure := p.command(tt.args); failure != "" {
			t.Fatalf("%q: %s", tt.args, failure)
		}

		if a.bridge.FastMode() != tt.want || !strings.Contains(p.lastNotice(), "fast mode") {
			t.Errorf("%q left fast mode %v, notice %q", tt.args, a.bridge.FastMode(), p.lastNotice())
		}
	}
}

func TestClaudeCommand_RejectsUnknownUse(t *testing.T) {
	p := servedCommand(t, testApp(t))

	for args, want := range map[string]string{
		"":           "usage: /claude",
		"fast maybe": "usage: /claude fast",
		"remove":     "usage: /claude",
		"add a b":    "an account name is",
	} {
		if failure := p.command(args); !strings.Contains(failure, want) {
			t.Errorf("%q = %q, want %q", args, failure, want)
		}
	}
}
