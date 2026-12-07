package crushbash

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-shared/hosttest"
	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-bg-tasks/internal/jobs"
)

func TestStopCommandAndCompletion(t *testing.T) {
	r := jobs.New(10)

	job, err := r.Start(filepath.Join(t.TempDir(), "logs"), t.TempDir(), "exec sh -c 'sleep 30'", true)
	if err != nil {
		t.Fatal(err)
	}
	defer job.Stop(time.Millisecond)

	items, err := bgCompletions(r)("stop " + job.ID[:5])
	if err != nil || len(items) != 1 || items[0].Value != "stop "+job.ID {
		t.Fatalf("completion: %v %v", items, err)
	}

	err = bgCommand(r)(sdk.Context{}, "stop "+job.ID)
	if err != nil {
		t.Fatal(err)
	}

	select {
	case <-job.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("job not reaped")
	}

	items, err = bgCompletions(r)("stop ")
	if err != nil || len(items) != 0 {
		t.Fatalf("finished completion: %v %v", items, err)
	}

	err = bgCommand(r)(sdk.Context{}, "list")
	if err == nil || !strings.Contains(err.Error(), "usage") {
		t.Fatalf("invalid command: %v", err)
	}
}

func TestBgCommandOverTheWire(t *testing.T) {
	agentDir(t)

	h := hosttest.Serve(t, Extension())

	if res := h.Command("bg", ""); res.Error != nil {
		t.Fatalf("/bg failed: %s", res.Error.Message)
	}

	notes := h.Called("ui.notify")
	if len(notes) != 1 || !strings.Contains(string(notes[0].Args), "No foreground bash command is running.") ||
		!strings.Contains(string(notes[0].Args), `"level":"warning"`) {
		t.Fatalf("notify calls = %+v, want the warning that nothing is running", notes)
	}

	for _, args := range []string{"stop nothing", "list", "stop"} {
		if res := h.Command("bg", args); res.Error == nil {
			t.Errorf("/bg %s succeeded, want an error", args)
		}
	}
}

func TestBgCompletionOffersStop(t *testing.T) {
	items, err := bgCompletions(jobs.New(10))("st")
	if err != nil || len(items) != 1 || items[0].Value != "stop" {
		t.Fatalf("completion = %v, %v, want stop", items, err)
	}

	items, err = bgCompletions(jobs.New(10))("x")
	if err != nil || len(items) != 0 {
		t.Fatalf("completion = %v, %v, want none", items, err)
	}
}
