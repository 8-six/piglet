package subagent

import (
	"errors"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-durable/internal/mode"
	"github.com/8-six/piglin/extensions/pig-durable/internal/settings"
)

func testManager(t *testing.T) *Manager {
	t.Helper()

	catalog, err := mode.Load(nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	cfg := settings.Defaults()
	cfg.Subagents.MaxDepth = 1

	return NewManager(NewRegistry(t.TempDir()), func() settings.Settings { return cfg },
		func() *mode.Catalog { return catalog }, func() (sdk.Context, bool) { return sdk.Context{}, false })
}

func TestManager_StartRejectsBadRequests(t *testing.T) {
	m := testManager(t)

	for _, tt := range []struct {
		req   Request
		depth int
		want  error
	}{
		{Request{Prompt: " "}, 0, errPromptRequired},
		{Request{Prompt: "p"}, 2, errDepth},
		{Request{Prompt: "p", Mode: "nope"}, 0, errUnknownType},
		{Request{Prompt: "p", Resume: "nope"}, 0, errNoSubagent},
	} {
		_, err := m.Start(sdk.Context{}, tt.req, tt.depth)
		if !errors.Is(err, tt.want) {
			t.Errorf("Start(%+v) = %v", tt.req, err)
		}
	}
}

func TestManager_SteerStopAndPromote(t *testing.T) {
	m := testManager(t)
	m.Registry.add(newRun("q", Queued))

	for _, err := range []error{m.Steer("x", "m"), m.Stop("x")} {
		if !errors.Is(err, errNoSubagent) {
			t.Errorf("missing run = %v", err)
		}
	}

	err := m.Steer("q", "m")
	if !errors.Is(err, errSubagent) {
		t.Errorf("steer queued = %v", err)
	}

	_, err = m.Start(sdk.Context{}, Request{Prompt: "p", Resume: "q"}, 0)
	if !errors.Is(err, errSubagent) {
		t.Errorf("resume queued = %v", err)
	}

	moved := m.Promote()
	if len(moved) != 1 || len(m.Promote()) != 0 {
		t.Errorf("moved = %v", moved)
	}

	err = m.Stop("q")
	if err != nil {
		t.Errorf("stop = %v", err)
	}
}

func TestManager_FailedStartIsKeptForDelivery(t *testing.T) {
	m := testManager(t)

	_, err := m.failStart(newRun("f", Queued), errBoom)
	run, ok := m.Registry.Get("f")

	if !errors.Is(err, errBoom) || !ok || run.status != Failed || !run.needsDelivery() {
		t.Errorf("run = %v, %v", run, err)
	}
}
