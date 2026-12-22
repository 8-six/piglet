package jobs

import (
	"testing"
)

func TestRegistry_KeepsOnlyTheNewestFinished(t *testing.T) {
	r := New(2)

	first := startJob(t, r, "echo one")
	<-first.Done()

	second := startJob(t, r, "exit 3")
	<-second.Done()

	if _, ok := r.Get(first.ID); !ok || len(r.List()) != 2 || second.Snapshot().ExitCode != 3 {
		t.Fatalf("jobs = %d", len(r.List()))
	}

	r.SetKeep(1)

	if _, ok := r.Get(first.ID); ok || len(r.List()) != 1 {
		t.Errorf("the oldest job was kept: %d", len(r.List()))
	}

	r.SetKeep(-1)

	if len(r.List()) != 0 {
		t.Error("a negative keep kept jobs")
	}
}

func TestRegistry_StartFailsInAMissingDirectory(t *testing.T) {
	_, err := New(1).Start(t.TempDir()+"/logs", "/nonexistent", "true", false, Shell{})
	if err == nil {
		t.Error("started in a missing directory")
	}
}
