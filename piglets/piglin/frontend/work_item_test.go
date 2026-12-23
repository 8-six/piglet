package frontend

import (
	"slices"
	"testing"

	"github.com/8-six/piglin/frontend/jobs"
)

func TestWorkKey_StopsWhatRuns(t *testing.T) {
	s, h := testSession(t)
	withEditor(s, "")
	withWork(s)
	s.openPage(pageAgents)

	if !s.workKey("x") || !s.workOpen {
		t.Fatal("x left the page")
	}

	s.openPage(pageJobs)
	s.openDetail()

	// A newer job moves the list, not the page.
	s.live.state.Jobs = slices.Insert(s.live.state.Jobs, 0, jobs.Job{ID: "new", Ended: 1})

	if !s.workKey("x") || !slices.Equal(h.sent, []string{"/agent stop a", "/bg stop j1"}) {
		t.Errorf("sent = %q", h.sent)
	}

	s.live.state.Jobs[1].Ended = 2

	if s.stopCommand() != "" {
		t.Error("a job that ended can be stopped")
	}

	s.live.state.Jobs = s.live.state.Jobs[:1]

	if _, ok := s.shownJob(); ok {
		t.Error("the page of a forgotten job shows another one")
	}
}
