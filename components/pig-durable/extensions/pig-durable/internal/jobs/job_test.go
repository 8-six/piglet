package jobs

import (
	"syscall"
	"testing"
	"time"
)

func startJob(t *testing.T, r *Registry, command string) *Job {
	t.Helper()

	j, err := r.Start(t.TempDir()+"/logs", t.TempDir(), command, false, Shell{})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { j.Stop(0) })

	return j
}

func TestJob_PromoteOnceWhileRunning(t *testing.T) {
	j := startJob(t, New(1), "sleep 30")

	if !j.Promote() || j.Promote() || !j.Snapshot().Background {
		t.Error("promotion is not once")
	}

	<-j.Promoted()

	if j.PID() <= 0 || !j.Snapshot().Running {
		t.Errorf("snapshot = %+v", j.Snapshot())
	}

	j.Stop(5 * time.Second)
	<-j.Done()

	if s := j.Snapshot(); s.Running || s.ExitCode != -1 || j.Promote() {
		t.Errorf("stopped = %+v", s)
	}
}

func TestJob_StopKillsAProcessThatIgnoresTERM(t *testing.T) {
	j := startJob(t, New(1), "trap '' TERM; while :; do sleep 0.05; done")

	time.Sleep(200 * time.Millisecond) // let bash install the trap
	j.Stop(50 * time.Millisecond)

	select {
	case <-j.Done():
	case <-time.After(10 * time.Second):
		t.Fatalf("pid %d survived %v", j.PID(), syscall.SIGKILL)
	}
}
