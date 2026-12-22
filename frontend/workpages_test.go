package frontend

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/truffle/frontend/agents"
	"github.com/8-six/truffle/frontend/livefile"
)

// withWork gives the session a running subagent, two background jobs and a to-do list.
func withWork(s *session) {
	s.live.state.Agents = &agents.Data{Runs: []agents.Run{
		{
			ID: "a", Mode: "explore", Description: "look around", Status: "running", Prompt: "p", Error: "e",
			Model: "m", Thinking: "high", Tool: "read", Turns: 2, MaxTurns: 5, Tokens: 100, Branch: "b",
		},
	}}
	s.live.state.Tasks = []livefile.Task{
		{Content: "done", Status: todoCompleted}, {Content: "now", Status: todoInProgress}, {Content: "later"},
	}
	s.foot = fe.Footer{ExtensionStatuses: []string{"bg: 2 jobs · make, sleep 9"}}
}

func TestWorkChips_LongAndShort(t *testing.T) {
	s := &session{}
	withWork(s)

	long := workChipText(workChips(s.live.view(), s.foot, false))
	short := workChipText(workChips(s.live.view(), s.foot, true))

	if long == short || short != "1 agent · 2 bg · 1/3 todos" {
		t.Errorf("long %q, short %q", long, short)
	}

	if s.page() != pageAgents || len(s.workPages()) != 3 {
		t.Errorf("pages = %q", s.workPages())
	}

	s.workOpen = true

	if got := s.boxWork(workChips(s.live.view(), s.foot, false)); len(got) != 4 || s.boxWork(nil) != nil {
		t.Errorf("chips = %+v", got)
	}
}
