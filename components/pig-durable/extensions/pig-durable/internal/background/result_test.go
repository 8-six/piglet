package background

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/8-six/piglin/extensions/pig-durable/internal/jobs"
)

// finishedJob runs command in the foreground and waits for it to end.
func finishedJob(t *testing.T, command string) *jobs.Job {
	t.Helper()

	logs := filepath.Join(t.TempDir(), "logs")

	err := os.Mkdir(logs, 0o700) // the registry only writes logs to a private directory
	if err != nil {
		t.Fatalf("Mkdir(%q) error = %v", logs, err)
	}

	job, err := jobs.New(4).Start(logs, t.TempDir(), command, false, jobs.Shell{})
	if err != nil {
		t.Fatalf("Start(%q) error = %v", command, err)
	}

	<-job.Done()

	return job
}

func TestResult_SucceedsTheCall(t *testing.T) {
	t.Parallel()

	got, err := result(finishedJob(t, "echo hello"))
	if err != nil {
		t.Fatalf("result() error = %v, want nil", err)
	}

	if !strings.Contains(got, "hello") {
		t.Errorf("result() = %q, want it to contain %q", got, "hello")
	}
}

func TestResult_FailureFailsTheCall(t *testing.T) {
	t.Parallel()

	got, err := result(finishedJob(t, "echo oops; exit 3"))
	if got != "" {
		t.Errorf("result() = %q, want no result", got)
	}

	if _, ok := errors.AsType[*commandError](err); !ok {
		t.Fatalf("result() error = %v, want a *commandError", err)
	}

	for _, want := range []string{"oops", "Command exited with code 3"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("result() error = %q, want it to contain %q", err, want)
		}
	}
}
