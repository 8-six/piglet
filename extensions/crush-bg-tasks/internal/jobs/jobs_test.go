package jobs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLifecycleAndRetention(t *testing.T) { //nolint:cyclop // The assertions cover one lifecycle and its retention.
	r := New(1)
	dir := filepath.Join(t.TempDir(), "logs")

	first, err := r.Start(dir, "", "printf hello; printf error >&2; exit 7", true)
	if err != nil {
		t.Fatal(err)
	}

	<-first.Done()

	if s := first.Snapshot(); s.Running || s.ExitCode != 7 || !s.Background {
		t.Fatalf("snapshot: %+v", s)
	}

	tail, err := Tail(first.LogPath, 1024)
	if err != nil || !strings.Contains(tail, "hello") || !strings.Contains(tail, "error") {
		t.Fatalf("tail %q: %v", tail, err)
	}

	info, err := os.Stat(first.LogPath)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("log mode: %v, %v", info, err)
	}

	second, err := r.Start(dir, "", "true", false)
	if err != nil {
		t.Fatal(err)
	}

	<-second.Done()
	// Pruning follows reaping and may run just after Done closes.
	deadline := time.Now().Add(time.Second)
	for len(r.List()) > 1 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}

	if _, ok := r.Get(first.ID); ok {
		t.Fatal("old finished job retained")
	}
}

func TestStopAndPromote(t *testing.T) {
	r := New(20)

	j, err := r.Start(filepath.Join(t.TempDir(), "logs"), "", "trap '' TERM; while :; do :; done", false)
	if err != nil {
		t.Fatal(err)
	}

	j.Promote()

	if !j.Snapshot().Background {
		t.Fatal("job was not promoted")
	}

	time.Sleep(50 * time.Millisecond)
	j.Stop(50 * time.Millisecond)

	select {
	case <-j.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("job did not stop")
	}

	if j.Snapshot().ExitCode != -1 {
		t.Fatalf("exit code: %d", j.Snapshot().ExitCode)
	}
}
