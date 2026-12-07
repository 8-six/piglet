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

func TestSetPlanReplacesThePlanAndDropsTheOldAccountsUsage(t *testing.T) {
	b := New(Deps{})
	b.plan, b.lastUsage = "max", "5h 14%"

	b.SetPlan(&recordingHost{statuses: map[string]string{}}, "pro")

	if b.currentPlan() != "pro" || b.lastUsage != "" {
		t.Errorf("plan %q, usage %q", b.currentPlan(), b.lastUsage)
	}

	b.lastUsage = "5h 3%"
	b.SetPlan(&recordingHost{statuses: map[string]string{}}, "pro")

	if b.lastUsage != "5h 3%" {
		t.Errorf("an unchanged plan dropped the usage: %q", b.lastUsage)
	}
}
