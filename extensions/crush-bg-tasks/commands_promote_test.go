package crushbash

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-shared/hosttest"

	"github.com/8-six/pig-crush/extensions/crush-bg-tasks/internal/jobs"
)

func TestPromote(t *testing.T) {
	r := jobs.New(20)
	if text, level := promote(r); !strings.Contains(text, "No foreground") || level != "warning" {
		t.Fatal("expected empty")
	}

	dir := t.TempDir()

	err := os.Chmod(dir, 0o700) //nolint:gosec // The registry requires a private searchable directory.
	if err != nil {
		t.Fatal(err)
	}

	j, err := r.Start(dir, t.TempDir(), "sleep 10", false)
	if err != nil {
		t.Fatal(err)
	}
	defer j.Stop(time.Millisecond)

	if got, level := promote(r); !strings.Contains(got, j.ID) || level != "info" {
		t.Fatal(got)
	}

	select {
	case <-j.Promoted():
	default:
		t.Fatal("not promoted")
	}
}

func TestPromoteShortcutNotifiesWhenNothingRuns(t *testing.T) {
	agentDir(t)

	h := hosttest.Serve(t, Extension())

	if res := h.Shortcut("ctrl+shift+b"); res.Error != nil {
		t.Fatalf("shortcut failed: %s", res.Error.Message)
	}

	notes := h.Called("ui.notify")
	if len(notes) != 1 || !strings.Contains(string(notes[0].Args), "No foreground bash command is running.") {
		t.Fatalf("notify calls = %+v, want the warning", notes)
	}
}
