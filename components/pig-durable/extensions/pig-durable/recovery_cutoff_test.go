package pigdurable

import (
	"strings"
	"testing"

	"github.com/8-six/truffle/extensions/pig-durable/internal/journal"
)

func sampleCutOff() cutOff {
	return cutOff{
		agents: []journal.Record{{ID: "a-1", Agent: &journal.Agent{Mode: "explore"}}},
		jobs: []journal.Record{
			{ID: "j1", Job: &journal.Job{Command: "make", Log: "/l"}}, {ID: "j2", Job: &journal.Job{}},
		},
		goal: "ship", turn: true,
	}
}

func TestCutOff_SummaryCountsEachKind(t *testing.T) {
	if got := sampleCutOff().summary(); got != "1 subagent, 2 bash jobs, the goal, the last turn" {
		t.Errorf("summary = %q", got)
	}

	if !(cutOff{}).empty() || sampleCutOff().empty() {
		t.Error("empty is wrong")
	}
}

func TestCutOff_NoticeAndDetails(t *testing.T) {
	work := sampleCutOff()
	got := work.notice([]string{"make"})

	for _, want := range []string{"Subagent a-1 is being resumed", "not run again", "\nmake\n", "last turn was cut off"} {
		if !strings.Contains(got, want) {
			t.Errorf("notice lacks %q:\n%s", want, got)
		}
	}

	details := work.details()
	jobs, _ := details[detailJobs].([]any)

	turn, _ := details[detailTurn].(bool)
	if len(jobs) != 2 || !turn {
		t.Errorf("details = %v", details)
	}
}
