package subagent

import (
	"strings"
	"testing"
	"time"
)

func TestRegistry_NewIDIsSafeAndUnique(t *testing.T) {
	g := NewRegistry(t.TempDir())
	a, b := g.NewID("My Mode!"), g.NewID("")

	if !strings.HasPrefix(a, "my-mode--") || !strings.HasPrefix(b, "agent-") || a == b {
		t.Errorf("ids = %q, %q", a, b)
	}
}

func TestRegistry_PruneKeepsNewestAndUndelivered(t *testing.T) {
	g := NewRegistry(t.TempDir())
	changes := 0
	g.OnChange = func() { changes++ }

	for i, id := range []string{"a", "b", "c", "d"} {
		r := newRun(id, Done)
		r.started = time.Unix(int64(i), 0)
		r.undelivered = id == "a"
		g.add(r)
	}

	running := newRun("e", Running)
	g.add(running)
	g.bindChild("session-b", running)
	g.prune(1)

	left := make([]string, 0, len(g.Snapshots()))
	for _, s := range g.Snapshots() {
		left = append(left, s.ID)
	}

	if strings.Join(left, "") != "ead" || changes == 0 {
		t.Errorf("left = %v", left)
	}

	if _, ok := g.Child("session-b"); !ok {
		t.Error("the child binding is gone")
	}

	g.DisposeAll()

	if _, ok := g.Child(""); ok || len(g.Snapshots()) != 0 {
		t.Error("runs survived disposal")
	}
}
