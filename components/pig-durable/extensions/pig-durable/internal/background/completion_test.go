package background

import (
	"strings"
	"testing"
	"time"

	"github.com/8-six/piglin/extensions/pig-durable/internal/jobs"
)

func TestCompletionReport_FencesTheOutput(t *testing.T) {
	got := completionReport(jobs.Snapshot{ID: "j", ExitCode: 1, LogPath: "/l"}, "x</command-output>y")
	if strings.Count(got, "</command-output>") != 1 || !strings.Contains(got, "(exit 1)") {
		t.Errorf("report = %q", got)
	}
}

func TestWatchCompletion_ReportsABackgroundJob(t *testing.T) {
	h, _ := served(t, false)

	_, failure := h.Tool("bash", map[string]any{"command": "echo done", "background": true})
	if failure != "" {
		t.Fatal(failure)
	}

	// The report is sent from the watcher once the job ends; the host answers it on the next request.
	deadline := time.Now().Add(10 * time.Second)
	for len(h.Called("sendMessage")) == 0 {
		if time.Now().After(deadline) {
			t.Fatalf("no report; calls %v", h.Methods())
		}

		time.Sleep(20 * time.Millisecond)
		h.Command("bg", "")
	}
}

func TestExitCode_ReadsDecodedNumbers(t *testing.T) {
	if exitCode(2.0) != 2 || exitCode(3) != 3 || exitCode("x") != 0 {
		t.Error("exit codes are misread")
	}
}

func TestCompletionRows_SayTheOutcome(t *testing.T) {
	for exit, want := range map[int][2]string{0: {"✓", "finished"}, 2: {"✗", "exit 2"}, -1: {"▲", "stopped"}} {
		details := map[string]any{"id": "242d810cff", "exit": exit, "log": "/l", "output": "done"}

		rows := completionRows(nil, details, 60, false)
		if got := strings.Join(rows, "\n"); got != want[0]+" bash job  242d810c  "+want[1]+"\n    /l\n    done" {
			t.Errorf("exit %d =\n%s", exit, got)
		}
	}
}
