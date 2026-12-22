package agents

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/8-six/truffle/extensions/pig-durable/internal/subagent"
	"github.com/8-six/truffle/extensions/pig-durable/internal/worktree"
)

func TestRunInfos_NewestFirstAndCut(t *testing.T) {
	snaps := make([]subagent.Snapshot, MaxListed+1)
	for i := range snaps {
		snaps[i].Turns = i
	}

	got := runInfos(snaps)
	if len(got) != MaxListed || got[0].Turns != MaxListed {
		t.Errorf("runs = %d, first %d", len(got), got[0].Turns)
	}

	info := runInfo(subagent.Snapshot{
		Started: time.UnixMilli(5), Prompt: strings.Repeat("p", PromptRunes+1),
		Err: errors.New("x"), Worktree: &worktree.Worktree{Branch: "b"}, //nolint:err113 // a one-off for this test
	})
	if info.Started != 5 || info.Ended != 0 || info.Error != "x" || info.Branch != "b" ||
		len([]rune(info.Prompt)) != PromptRunes+1 {
		t.Errorf("info = %+v", info)
	}
}

func TestAgents_PublishesOnlyChanges(t *testing.T) {
	s := serve(t)
	s.Emit("session_start", map[string]any{})

	s.a.publish()

	if len(s.a.last) == 0 {
		t.Fatal("nothing was published")
	}

	report := s.a.report()
	if report.Mode != "default" || len(report.Modes) == 0 {
		t.Errorf("report = %+v", report)
	}

	s.a.forget()

	if s.a.last != nil {
		t.Error("forget kept the report")
	}
}
