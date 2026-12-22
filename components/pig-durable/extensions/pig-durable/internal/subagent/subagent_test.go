package subagent

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/8-six/truffle/extensions/pig-durable/internal/settings"
)

// A reload disposes a run's session while its prompt is still returning; that used to crash the program.
func TestFinish_AfterTheSessionWasRemoved(t *testing.T) {
	m := NewManager(NewRegistry(t.TempDir()), settings.Defaults, nil, nil)
	run := &Run{ID: "a", status: Running, done: make(chan struct{})}

	m.finish(run, nil)

	select {
	case <-run.done:
	default:
		t.Fatal("a waiting tool call must be released")
	}

	if run.Snapshot().Status != Stopped {
		t.Fatalf("status = %s", run.Snapshot().Status)
	}

	if _, start := run.begin(); start {
		t.Fatal("a removed run must not start")
	}
}

// A transcript in the user's session directory is what --continue would reopen.
func TestTranscriptDir_StaysOutOfTheUsersSessions(t *testing.T) {
	got := TranscriptDir("/agent")
	if strings.HasPrefix(got, filepath.Join("/agent", "sessions")) || !strings.HasPrefix(got, "/agent/") {
		t.Fatalf("TranscriptDir = %q", got)
	}
}
