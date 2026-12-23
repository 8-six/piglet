package pigdurable

import (
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-durable/internal/agents"
	"github.com/8-six/piglin/extensions/pig-durable/internal/journal"
	"github.com/8-six/piglin/extensions/pig-durable/internal/pigmock"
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

func TestRegisterRecovery_OnlyATurnThatAQuitCutStaysUnfinished(t *testing.T) {
	for name, tc := range map[string]struct {
		settled map[string]any
		want    int
	}{
		"cut by a quit":     {map[string]any{"aborted": true, "quit": true}, 1},
		"stopped with esc":  {map[string]any{"aborted": true}, 2},
		"ended on its own":  {map[string]any{"aborted": false}, 2},
		"plain PiG, no key": {map[string]any{}, 2},
	} {
		t.Run(name, func(t *testing.T) {
			pigmock.AgentDir(t)

			h := pigmock.Start(t, t.TempDir(), func(e *sdk.Extension) {
				gate := &journal.Gate{}
				modes := agents.Register(e, gate)
				registerRecovery(e, &recovery{gate: gate, agents: modes})
			})

			h.Emit(sdk.EventAgentStart, map[string]any{})
			h.Emit(sdk.EventAgentSettled, tc.settled)

			if got := len(h.Called("appendEntry")); got != tc.want {
				t.Errorf("records of the turn = %d, want %d", got, tc.want)
			}
		})
	}
}
