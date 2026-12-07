package bridge

import (
	"slices"
	"testing"
)

func TestAccountDirIsPerSessionAndEmptyClearsIt(t *testing.T) {
	b := New(Deps{})

	b.SetAccountDir("s1", "/work/.claude")
	b.SetAccountDir("s2", "/home/.claude")

	if b.accountDir("s1") != "/work/.claude" || b.accountDir("s2") != "/home/.claude" || b.accountDir("s3") != "" {
		t.Errorf("dirs = %q %q %q", b.accountDir("s1"), b.accountDir("s2"), b.accountDir("s3"))
	}

	b.SetAccountDir("s1", "")

	if b.accountDir("s1") != "" {
		t.Errorf("an empty dir kept %q", b.accountDir("s1"))
	}

	b.SetAccountDir("", "/ignored")

	if b.accountDir("") != "" {
		t.Error("a session with no id got an account")
	}
}

func TestAccountEnvAddsTheSessionsConfigDirectoryOnly(t *testing.T) {
	b := New(Deps{})
	b.SetAccountDir("s1", "/work/.claude")

	if got := b.accountEnv("s1", []string{"A=1"}); !slices.Equal(got, []string{"A=1", "CLAUDE_CONFIG_DIR=/work/.claude"}) {
		t.Errorf("env = %v", got)
	}

	if got := b.accountEnv("other", []string{"A=1"}); !slices.Equal(got, []string{"A=1"}) {
		t.Errorf("env = %v", got)
	}
}

func TestSetPlanNamesTheUsageEvents(t *testing.T) {
	b := New(Deps{})
	b.SetPlan("pro")

	if b.Plan() != "pro" {
		t.Errorf("plan = %q", b.Plan())
	}
}

func TestSwitchAccountMovesTheSessionAndClosesItsLiveQuery(t *testing.T) {
	b, _, _ := newTestBridge(t, false)
	q := newQueryContext()
	q.piSessionID, q.activeQuery = "s1", newFakeClient()
	b.registerContext(q)

	b.SwitchAccount("s1", "/work/.claude")

	if b.accountDir("s1") != "/work/.claude" {
		t.Errorf("dir = %q", b.accountDir("s1"))
	}

	q.mu.Lock()
	stopped := q.activeQuery == nil && q.abandoned
	q.mu.Unlock()

	if !stopped || b.hasActiveQuery() {
		t.Error("the session's live Claude Code was left running on the old account")
	}
}
