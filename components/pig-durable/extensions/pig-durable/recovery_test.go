package pigdurable

import (
	"strings"
	"testing"

	"github.com/8-six/truffle/extensions/pig-durable/internal/journal"
)

func TestInterrupted_ListsWhatWasCutOff(t *testing.T) {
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

// A fork copies the parent's records; its own reopening must find nothing of the parent's to resume.
func TestDisowned_AForkOwnsNoneOfItsParentsWork(t *testing.T) {
	state := journal.State{
		Agents: []journal.Record{
			{Kind: journal.KindAgent, ID: "a", Status: journal.StatusRunning},
			{Kind: journal.KindAgent, ID: "b", Status: journal.StatusDone},
		},
		Jobs:        []journal.Record{{Kind: journal.KindJob, ID: "j", Status: journal.StatusRunning}},
		TurnRunning: true,
	}

	records := disowned(state)
	if len(records) != 3 {
		t.Fatalf("records = %+v", records)
	}

	for _, r := range records {
		if r.Unfinished() {
			t.Errorf("%s stays unfinished", r.ID)
		}
	}
}
