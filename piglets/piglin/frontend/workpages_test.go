package frontend

import (
	"testing"

	"github.com/8-six/piglin/frontend/agents"
	"github.com/8-six/piglin/frontend/corestate"
	"github.com/8-six/piglin/frontend/jobs"
)

// withWork gives the session a running subagent, two background jobs and a to-do list.
func withWork(s *session) {
	s.live.state.Agents = &agents.Data{Runs: []agents.Run{
		{
			ID: "a", Mode: "explore", Description: "look around", Status: "running", Prompt: "p", Error: "e",
			Model: "m", Thinking: "high", Tool: "read", Turns: 2, MaxTurns: 5, Tokens: 100, Branch: "b",
		},
	}}
	s.live.state.Tasks = []corestate.Task{
		{Content: "done", Status: todoCompleted}, {Content: "now", Status: todoInProgress}, {Content: "later"},
	}
	s.live.state.Jobs = []jobs.Job{{ID: "j1", Command: "make"}, {ID: "j2", Command: "sleep 9"}}
}

func TestWorkChips_LongAndShort(t *testing.T) {
	s := &session{}
	withWork(s)

	long := workChipText(workChips(s.live.view(), chipsWhole))
	short := workChipText(workChips(s.live.view(), chipsShort))

	if long == short || short != "1 agent · 2 jobs · 1/3 to-dos" {
		t.Errorf("long %q, short %q", long, short)
	}

	if least := workChipText(workChips(s.live.view(), chipsLeast)); least != "1 agent · 2 jobs · 1/3" {
		t.Errorf("least = %q", least)
	}

	if s.page() != pageAgents || len(s.workPages()) != 3 {
		t.Errorf("pages = %q", s.workPages())
	}

	s.workOpen = true

	got := s.boxWork(s.palette, workChips(s.live.view(), chipsWhole))
	if len(got) != 3 || s.boxWork(s.palette, nil) != nil {
		t.Errorf("chips = %+v", got)
	}
}

func TestWorkPages_KeepWhatEnded(t *testing.T) {
	s := &session{}
	s.live.state.Jobs = []jobs.Job{{ID: "j", Ended: 1}}

	if len(workChips(s.live.view(), chipsWhole)) != 0 || s.page() != pageJobs {
		t.Errorf("page = %q", s.page())
	}

	s.live.state.Tasks = []corestate.Task{{Content: "a"}}

	if s.page() != pageTodos {
		t.Errorf("the page opens on %q, not on what the border counts", s.page())
	}
}
