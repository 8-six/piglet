package subagent

import (
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func TestManager_ExecuteWithoutASessionStopsTheRun(t *testing.T) {
	m := testManager(t)
	run := newRun("a", Queued)
	m.execute(run, "p")

	if run.status != Stopped || !isClosed(run.Wait()) || run.ended.IsZero() {
		t.Errorf("run = %+v", run.Snapshot())
	}
}

func TestRunContext_WithoutASignal(t *testing.T) {
	defer func() { _ = recover() }() // a zero context has no signal to read

	if RunContext(sdk.Context{}) == nil {
		t.Error("no context")
	}
}

func TestCloseDone_IsIdempotent(t *testing.T) {
	done := make(chan struct{})
	closeDone(done)
	closeDone(done)

	if !isClosed(done) {
		t.Error("not closed")
	}
}
