package bridge

import (
	"os"
	"testing"
)

func TestBridge_SessionCwdFallsBackToTheProcess(t *testing.T) {
	b := New(Deps{AgentDir: t.TempDir()})
	b.rememberSessionCwd("a", "/x")

	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	if b.sessionCwdFor("a") != "/x" || b.sessionCwdFor("b") != wd {
		t.Error("cwd lookup is wrong")
	}

	b.forgetSessionCwd("a")

	if b.sessionCwdFor("a") != wd {
		t.Error("a forgotten cwd stayed")
	}
}

func TestBridge_SummarySessionSurvivesUntilForgotten(t *testing.T) {
	b := New(Deps{AgentDir: t.TempDir()})
	b.rememberSummarySession("a")
	b.forgetSummarySession("b")

	for range 2 {
		if got, ok := b.summarySessionFor(); !ok || got != "a" {
			t.Errorf("summary session = %q, %v", got, ok)
		}
	}

	b.forgetSummarySession("a")

	if _, ok := b.summarySessionFor(); ok {
		t.Error("the summary session stayed")
	}
}
