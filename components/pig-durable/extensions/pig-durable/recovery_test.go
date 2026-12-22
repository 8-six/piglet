package pigdurable

import (
	"strings"
	"testing"

	"github.com/8-six/truffle/extensions/pig-durable/internal/journal"
)

func TestInterrupted(t *testing.T) {
	state := journal.State{
		Agents: []journal.Record{
			{ID: "a", Status: journal.StatusRunning},
			{ID: "b", Status: journal.StatusDone},
			{ID: "c", Status: journal.StatusQueued},
		},
		Jobs:        []journal.Record{{ID: "j", Status: journal.StatusRunning}, {ID: "k", Status: journal.StatusLost}},
		TurnRunning: true,
	}

	work := interrupted(state, "ship it")
	if want := "2 subagents, 1 bash job, the goal, the last turn"; work.summary() != want {
		t.Fatalf("summary = %q", work.summary())
	}

	notice := work.notice([]string{"bash job j: make (log /l)"})
	for _, want := range []string{"Subagent a is being resumed", "not run again", "bash job j: make", "cut off"} {
		if !strings.Contains(notice, want) {
			t.Errorf("notice lacks %q:\n%s", want, notice)
		}
	}

	if !interrupted(journal.State{}, "").empty() || work.empty() {
		t.Fatal("empty is wrong")
	}
}
