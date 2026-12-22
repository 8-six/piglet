package jobs

import (
	"strings"
	"testing"
	"time"
)

func TestStart_AProcessLeftBehindDoesNotHoldTheJob(t *testing.T) {
	r := New(1)
	dir := t.TempDir() + "/logs"

	job, err := r.Start(dir, t.TempDir(), "sleep 30 & echo started", false, Shell{})
	if err != nil {
		t.Fatal(err)
	}

	defer job.Stop(time.Second)

	select {
	case <-job.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("the job waits for the background process")
	}

	out, err := Tail(job.LogPath, 1000)
	if err != nil || !strings.Contains(out, "started") || !strings.Contains(out, "still running") {
		t.Fatalf("log = %q, %v", out, err)
	}
}
