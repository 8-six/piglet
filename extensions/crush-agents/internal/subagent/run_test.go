package subagent

import (
	"testing"
	"time"
)

func TestStatusAndElapsed(t *testing.T) {
	if Running.Finished() || !Done.Finished() || !Failed.Finished() || !Stopped.Finished() {
		t.Fatal("incorrect terminal status")
	}

	start := time.Unix(100, 0)

	s := Snapshot{Started: start, Ended: start.Add(3 * time.Second)}
	if got := s.Elapsed(start.Add(time.Hour)); got != 3*time.Second {
		t.Fatalf("elapsed = %v", got)
	}
}

func TestStoppedQueuedRunDoesNotBegin(t *testing.T) {
	r := &Run{status: Queued}

	err := r.stop()
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := r.begin(); ok {
		t.Fatal("stopped run began")
	}

	if r.status != Queued {
		t.Fatalf("status = %s", r.status)
	}
}
