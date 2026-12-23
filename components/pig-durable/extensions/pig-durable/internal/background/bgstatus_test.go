package background

import (
	"testing"
	"time"

	"github.com/8-six/piglin/extensions/pig-durable/internal/jobs"
)

func TestFirstLine_TrimsTheCommand(t *testing.T) {
	if firstLine("\n  make test\nmore") != "make test" || firstLine("") != "" {
		t.Error("first line is wrong")
	}
}

func TestPublishJobs_ShowsRunningBackgroundJobs(t *testing.T) {
	h, _ := served(t, false)

	_, failure := h.Tool("bash", map[string]any{"command": "sleep 30", "background": true})
	if failure != "" {
		t.Fatal(failure)
	}

	calls := h.Called("ui.setStatus")
	if len(calls) == 0 || calls[len(calls)-1]["text"] != "bg: 1 job · sleep 30" {
		t.Errorf("status = %v", calls)
	}
}

func TestJobReport_TellsHowEachBackgroundJobGoes(t *testing.T) {
	r := jobs.New(5)

	t.Cleanup(func() { shutdownJobs(r) })

	start := func(command string, background bool) *jobs.Job {
		job, err := r.Start(t.TempDir()+"/l", t.TempDir(), command, background, jobs.Shell{})
		if err != nil {
			t.Fatal(err)
		}

		remember(job, command)

		return job
	}

	<-start("exit 3", true).Done()
	start("sleep 30", false)

	time.Sleep(time.Millisecond) // the order is by start time

	start("sleep 31", true)

	jobsMu.Lock()
	defer jobsMu.Unlock()

	got := jobReport(r)
	if len(got) != 2 || got[0].Command != "sleep 31" || got[0].Ended != 0 || got[1].Exit != 3 || got[1].Ended == 0 {
		t.Errorf("report = %+v", got)
	}

	if len(jobReport(nil)) != 0 {
		t.Error("no registry has jobs")
	}
}
