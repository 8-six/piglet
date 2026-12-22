package bridge

import (
	"slices"
	"testing"
)

func TestBridge_AccountDirSetsTheChildEnv(t *testing.T) {
	b := New(Deps{AgentDir: t.TempDir()})
	b.SetAccountDir("", "/ignored")
	b.SetAccountDir("a", "/acct")

	if got := b.accountEnv("a", []string{"X=1"}); !slices.Equal(got, []string{"X=1", "CLAUDE_CONFIG_DIR=/acct"}) {
		t.Errorf("env = %v", got)
	}

	b.SwitchAccount("a", "")

	if got := b.accountEnv("a", nil); got != nil || b.accountDir("") != "" {
		t.Errorf("cleared env = %v", got)
	}
}

func TestBridge_SessionEventsTrackTheSession(t *testing.T) {
	h := newHarness(t)
	h.host.id = "pi-9"
	h.b.OnSessionStart(h.host, "startup", "")
	h.b.OnSessionBeforeCompact(h.host)

	if got, _ := h.b.summarySessionFor(); got != "pi-9" || h.b.sessionCwdFor("pi-9") != h.host.cwd {
		t.Errorf("summary = %q", got)
	}

	h.b.OnSessionCompact(h.host, "session_compact")

	if _, ok := h.b.summarySessionFor(); ok || !h.b.hasRewriteMark("pi-9") {
		t.Error("compaction did not mark the rewrite")
	}

	h.b.OnSessionBeforeTree(h.host)
	h.b.OnSessionCompactFailed(h.host)
	h.b.OnSessionTree(h.host)
	h.b.OnAgentStart(h.host)
	h.b.OnTurnStart(h.host)
	h.b.OnSessionShutdown(h.host)

	if _, ok := h.b.summarySessionFor(); ok {
		t.Error("the summary session stayed")
	}
}
