package frontend

import (
	"slices"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/truffle/frontend/agents"
	"github.com/8-six/truffle/frontend/livefile"
	"github.com/8-six/truffle/frontend/modelpicker"
)

func TestStatuses_SplitTheBackgroundJobs(t *testing.T) {
	foot := fe.Footer{ExtensionStatuses: []string{"mode: plan", "bg: 1 job · make", "other"}}

	if bgJobs(foot) != "1 job · make" || bgJobs(fe.Footer{}) != "" {
		t.Errorf("jobs = %q", bgJobs(foot))
	}

	if got := mixStatuses(foot.ExtensionStatuses); !slices.Equal(got, []string{"other"}) {
		t.Errorf("statuses = %q", got)
	}

	if groupGap(nil) != nil || len(groupGap([]modelpicker.Entry{{}})) != 1 {
		t.Error("the gap is wrong")
	}
}

func TestRuns_OnlyTheLiveOnes(t *testing.T) {
	live := livefile.Live{Agents: &agents.Data{Runs: []agents.Run{
		{ID: "a", Status: "running"}, {ID: "b", Status: "done"},
	}}}

	if got := liveRuns(live); len(got) != 1 || got[0].ID != "a" {
		t.Errorf("runs = %+v", got)
	}

	if got := runStatuses(live); got["b"] != "done" || runStatuses(livefile.Live{}) != nil {
		t.Errorf("statuses = %v", got)
	}
}

func TestTrimBlankRows_KeepsTheEditorRow(t *testing.T) {
	s := &session{editorRow: 2}

	got := s.trimBlankRows([]string{"", "a", "ed", "", ""})
	if !slices.Equal(got, []string{"a", "ed"}) || s.editorRow != 1 {
		t.Errorf("rows = %q, editor at %d", got, s.editorRow)
	}
}
