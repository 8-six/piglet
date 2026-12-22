package frontend

import (
	"strings"
	"testing"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"
)

func TestBgJobs_RemembersWhenEachWasFirstSeen(t *testing.T) {
	s := &session{}
	foot := fe.Footer{ExtensionStatuses: []string{"bg: 1 job · make"}}
	first := time.Unix(100, 0)

	s.bgJobs(foot, first)

	if got := s.bgJobs(foot, first.Add(time.Minute)); len(got) != 1 || !got[0].since.Equal(first) {
		t.Errorf("jobs = %+v", got)
	}

	s.bgJobs(fe.Footer{}, first)

	if len(s.jobSeen) != 0 {
		t.Errorf("seen = %v", s.jobSeen)
	}
}

func TestPickRows_ScrollsAndCountsTheRest(t *testing.T) {
	rows := make([]string, workListRows+3)
	for i := range rows {
		rows[i] = "r"
	}

	got := ansi.Strip(strings.Join((&session{}).pickRows(rows, rows, len(rows)-1, 20), "\n"))
	if !strings.Contains(got, "↑ 3 more") || strings.Contains(got, "↓") {
		t.Errorf("rows =\n%s", got)
	}
}

func TestWrapped_CutsALongText(t *testing.T) {
	got := (&session{}).wrapped(strings.Repeat("word ", 40), "", 12)
	if len(got) != promptRows || !strings.HasSuffix(ansi.Strip(got[len(got)-1]), "…") {
		t.Errorf("lines = %q", got)
	}
}
