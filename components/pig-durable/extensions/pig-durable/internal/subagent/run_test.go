package subagent

import (
	"testing"
	"time"
)

func newRun(id string, status Status) *Run {
	return &Run{ID: id, Mode: "m", Depth: 1, status: status, done: make(chan struct{}), moved: make(chan struct{})}
}

func TestRun_PromoteOnceWhileUnfinished(t *testing.T) {
	r := newRun("a", Running)

	if !r.Promote() || r.Promote() || !isClosed(r.Moved()) {
		t.Error("promotion is not once")
	}

	if newRun("b", Done).Promote() {
		t.Error("a finished run was promoted")
	}
}

func TestRun_FetchDeliversOnlyFinishedRuns(t *testing.T) {
	r := newRun("a", Running)
	r.undelivered = true
	r.Fetch()

	if !r.needsDelivery() {
		t.Error("a running run was marked delivered")
	}

	r.status = Done
	r.Fetch()

	if r.needsDelivery() {
		t.Error("a fetched report still needs delivery")
	}
}

func TestSnapshot_Elapsed(t *testing.T) {
	start := time.Unix(10, 0)

	for want, s := range map[time.Duration]Snapshot{
		0:               {},
		2 * time.Second: {Started: start, Ended: time.Unix(12, 0)},
		5 * time.Second: {Started: start},
	} {
		if got := s.Elapsed(time.Unix(15, 0)); got != want {
			t.Errorf("Elapsed(%+v) = %v", s, got)
		}
	}
}

func TestRun_StopBeforeTheSessionStarts(t *testing.T) {
	r := newRun("a", Queued)

	err := r.stop()
	if err != nil {
		t.Fatal(err)
	}

	if _, start := r.begin(); start {
		t.Error("a stopped run began")
	}
}
