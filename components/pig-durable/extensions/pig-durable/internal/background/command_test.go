package background

import (
	"strings"
	"testing"

	"github.com/8-six/piglin/extensions/pig-kit/subcommand"

	"github.com/8-six/piglin/extensions/pig-durable/internal/jobs"
)

func TestBGCommand_PromotesAndStops(t *testing.T) {
	h, m := served(t, false)

	if failure := h.Command("bg", ""); failure != "" || h.Notice() != "No background jobs." {
		t.Errorf("idle = %q, %q", failure, h.Notice())
	}

	job, err := m.jobs.Start(t.TempDir()+"/l", t.TempDir(), "sleep 30", false, jobs.Shell{})
	if err != nil {
		t.Fatal(err)
	}

	if failure := h.Command("bg", ""); failure != "" || h.Notice() != "Moved to the background: " {
		t.Errorf("promote = %q, %q", failure, h.Notice())
	}

	items, err := subcommand.Completions(bgSubcommands(m.jobs))("stop ")
	if err != nil || len(items) != 1 || items[0].Value != "stop "+job.ID {
		t.Errorf("items = %v, %v", items, err)
	}

	if failure := h.Command("bg", "stop "+job.ID); failure != "" {
		t.Errorf("stop = %q", failure)
	}

	<-job.Done()

	for args, want := range map[string]error{"stop " + job.ID: errNoRunningJob, "kill x": errBGUsage} {
		if failure := h.Command("bg", args); !strings.Contains(failure, want.Error()) {
			t.Errorf("%q = %q", args, failure)
		}
	}
}

func TestBGCommand_ListsTheJobs(t *testing.T) {
	h, m := served(t, false)

	job, err := m.jobs.Start(t.TempDir()+"/l", t.TempDir(), "sleep 30", true, jobs.Shell{})
	if err != nil {
		t.Fatal(err)
	}
	defer job.Stop(0)

	for _, args := range []string{"", "list"} {
		if failure := h.Command("bg", args); failure != "" || h.Notice() != "" {
			t.Errorf("/bg %s = %q, %q", args, failure, h.Notice())
		}
	}

	if got := jobRows(nil, m.jobs); len(got) != 1 || !strings.HasPrefix(got[0], job.ID+"  ") {
		t.Errorf("rows = %q", got)
	}
}
