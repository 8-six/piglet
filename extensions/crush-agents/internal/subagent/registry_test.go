package subagent

import (
	"strings"
	"testing"
	"time"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

func TestRegistryIDs(t *testing.T) {
	g := NewRegistry(t.TempDir())

	if id := g.NewID("Code Reviewer"); !strings.HasPrefix(id, "code-reviewer-") {
		t.Errorf("id = %s", id)
	}

	if _, ok := g.Child(""); ok {
		t.Error("empty session ID matched")
	}
}

func TestRegistryIDsDifferAcrossRegistries(t *testing.T) {
	a := NewRegistry(t.TempDir()).NewID("general")

	b := NewRegistry(t.TempDir()).NewID("general")
	if a == b {
		t.Fatalf("duplicate ID %s", a)
	}
}

func TestUndeliveredReportSurvivesPruning(t *testing.T) {
	registry := NewRegistry(t.TempDir())
	run := &Run{ID: "failed", status: Done, result: "report", done: make(chan struct{})}
	registry.add(run)
	manager := &Manager{Registry: registry, Latest: func() (sdk.Context, bool) { return sdk.Context{}, false }}
	manager.notify(run)
	registry.add(&Run{ID: "newer", status: Done, ended: time.Now().Add(time.Second)})
	registry.prune(1)

	kept, ok := registry.Get(run.ID)
	if !ok || kept.Snapshot().NotificationErr == nil || kept.Fetch().Result != "report" {
		t.Fatal("undelivered report was lost")
	}

	registry.prune(1)

	if _, ok := registry.Get(run.ID); ok {
		t.Fatal("collected report was not pruned")
	}
}

func TestRegistryRetentionCap(t *testing.T) {
	r := NewRegistry(t.TempDir())
	for i, id := range []string{"old", "middle", "new"} {
		r.add(&Run{ID: id, status: Done, started: time.Unix(int64(i), 0)})
	}

	r.prune(2)

	if _, ok := r.Get("old"); ok {
		t.Fatal("oldest run retained")
	}

	for _, id := range []string{"middle", "new"} {
		if _, ok := r.Get(id); !ok {
			t.Fatalf("%s removed", id)
		}
	}
}
