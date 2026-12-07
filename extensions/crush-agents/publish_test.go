package crushagents

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/mode"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/subagent"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/worktree"
)

var errBoom = errors.New("boom")

func TestRunInfosListNewestFirstAndCapped(t *testing.T) {
	snaps := make([]subagent.Snapshot, 0, MaxListed+5)

	for i := range MaxListed + 5 {
		snaps = append(snaps, subagent.Snapshot{ID: string(rune('a' + i%26)), Turns: i})
	}

	got := runInfos(snaps)
	if len(got) != MaxListed || got[0].Turns != MaxListed+4 {
		t.Errorf("listed %d, first has %d turns", len(got), got[0].Turns)
	}
}

func TestRunInfoCarriesWhatTheOverlayDraws(t *testing.T) {
	start := time.UnixMilli(1_700_000_000_000)
	r := runInfo(subagent.Snapshot{
		ID: "explore-1", Mode: "explore", Status: subagent.Failed, Started: start, Tokens: 900, Output: 40,
		Worktree: &worktree.Worktree{Branch: "crush-agents/explore-1", Path: "/w"}, Err: errBoom,
		Result: " " + strings.Repeat("x", ReportRunes+10),
	})

	if r.Started != start.UnixMilli() || r.Ended != 0 || r.Branch != "crush-agents/explore-1" || r.Error != "boom" {
		t.Errorf("run = %+v", r)
	}

	if n := len([]rune(r.Report)); n != ReportRunes+1 || !strings.HasSuffix(r.Report, "…") {
		t.Errorf("report has %d runes", n)
	}
}

func TestModeInfosMarkTheActiveMode(t *testing.T) {
	modes := []mode.Mode{{Name: "plan", Role: mode.RolePrimary}, {Name: "General", Role: mode.RoleSubagent}}

	got := modeInfos(modes, "general")
	if got[0].Active || !got[1].Active || got[0].Role != "primary" {
		t.Errorf("modes = %+v", got)
	}
}
