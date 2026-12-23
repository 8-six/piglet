package jobs

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestJob_StatusAndTime(t *testing.T) {
	now := time.UnixMilli(9000)

	for _, tt := range []struct {
		job    Job
		status string
		took   time.Duration
	}{
		{Job{Started: 1000}, "running", 8 * time.Second},
		{Job{Started: 1000, Ended: 3000}, "done", 2 * time.Second},
		{Job{Started: 1000, Ended: 3000, Exit: 2}, "failed", 2 * time.Second},
		{Job{Started: 1000, Ended: 3000, Exit: -1}, "stopped", 2 * time.Second},
	} {
		if tt.job.Status() != tt.status || tt.job.Elapsed(now) != tt.took {
			t.Errorf("%+v = %s after %v", tt.job, tt.job.Status(), tt.job.Elapsed(now))
		}
	}

	if got := (Job{Command: "a\n  \x1b[31mb"}).Line(); got != "a b" {
		t.Errorf("line = %q", got)
	}

	if Running([]Job{{}, {Ended: 1}}) != 1 {
		t.Error("a job that ended counts as running")
	}
}

func TestTail(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	write := func(text string) {
		err := os.WriteFile(path, []byte(text), 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}

	write("one\n\x1b[31mtwo\x1b[0m\nthree\n\n")

	if got := Tail(path, 2); !slices.Equal(got, []string{"two", "three"}) {
		t.Errorf("tail = %q", got)
	}

	write(strings.Repeat("a long line of output\n", 2000) + "end\n")

	if got := Tail(path, 5000); got[0] != "a long line of output" || got[len(got)-1] != "end" || len(got) > 1000 {
		t.Errorf("a long log: %d lines from %q", len(got), got[0])
	}

	write("")

	if Tail(path, 5) != nil || Tail(path+"x", 5) != nil || Tail(filepath.Dir(path), 5) != nil {
		t.Error("nothing to read has lines")
	}
}
