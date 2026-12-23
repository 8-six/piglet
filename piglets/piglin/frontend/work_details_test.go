package frontend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/agents"
	"github.com/8-six/piglin/frontend/jobs"
)

func TestJobDetails_ShowsTheEndOfTheOutput(t *testing.T) {
	s, _ := testSession(t)
	log := filepath.Join(t.TempDir(), "job.log")

	err := os.WriteFile(log, []byte(strings.Repeat("old\n", 40)+"error: no space\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	command := "make " + strings.Repeat("target ", 20)
	job := jobs.Job{ID: "j", Command: command, Log: log, Started: 1000, Ended: 3000, Exit: 2}
	text := ansi.Strip(strings.Join(s.jobDetails(job, time.Now(), 60), "\n"))

	for _, want := range []string{"exit 2 · 2s", "job.log", "error: no space", "Command"} {
		if !strings.Contains(text, want) {
			t.Errorf("the page lacks %q:\n%s", want, text)
		}
	}

	if strings.Count(text, "old") > 20 {
		t.Errorf("the page shows the whole log:\n%s", text)
	}
}

func TestAgentDetails_ShowsTheReport(t *testing.T) {
	s, _ := testSession(t)
	run := agents.Run{ID: "a", Mode: "explore", Status: agents.Done, Report: "first\n\n- second", Prompt: "look"}
	text := ansi.Strip(strings.Join(s.agentDetails(run, time.Now(), 60), "\n"))

	if !strings.Contains(text, "Report\n  first\n  \n  - second") || !strings.Contains(text, "Prompt\n  look") {
		t.Errorf("page =\n%s", text)
	}
}
