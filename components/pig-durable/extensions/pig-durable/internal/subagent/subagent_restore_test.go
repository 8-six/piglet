package subagent

import (
	"encoding/json"
	"testing"

	"github.com/8-six/piglin/extensions/pig-durable/internal/journal"
	"github.com/8-six/piglin/extensions/pig-durable/internal/permission"
	"github.com/8-six/piglin/extensions/pig-durable/internal/settings"
)

const (
	testMode   = "explore"
	transcript = "/tmp/x.jsonl"
)

func TestRestore_ShowsCutOffRunsAsStopped(t *testing.T) {
	m := NewManager(NewRegistry(t.TempDir()), settings.Defaults, nil, nil)

	policy, err := json.Marshal(permission.Policy{Rules: []permission.Rule{{Tool: "bash", Action: permission.Deny}}})
	if err != nil {
		t.Fatal(err)
	}

	cut := journal.Record{
		Kind: journal.KindAgent, ID: "explore-x-1", Status: journal.StatusRunning,
		Agent: &journal.Agent{Mode: testMode, Depth: 1, SessionFile: transcript, Policy: policy},
	}

	if !m.Restore(cut) || m.Restore(cut) {
		t.Fatal("a record is restored exactly once")
	}

	run, ok := m.Registry.Get(cut.ID)
	if !ok {
		t.Fatal("not registered")
	}

	s := run.Snapshot()
	if s.Status != Stopped || s.Err == nil || !s.Background || s.SessionFile != transcript {
		t.Fatalf("snapshot = %+v", s)
	}

	if run.Policy.Evaluate("", "bash", nil).Action != permission.Deny {
		t.Fatal("the recorded policy was lost")
	}

	select {
	case <-run.Wait():
	default:
		t.Fatal("a restored run has nothing to wait for")
	}
}

func TestRestore_NeverOpensARunWithAnUnreadablePolicy(t *testing.T) {
	m := NewManager(NewRegistry(t.TempDir()), settings.Defaults, nil, nil)
	m.Restore(journal.Record{
		ID: "a", Status: journal.StatusDone, Agent: &journal.Agent{SessionFile: transcript, Result: "ok"},
	})

	run, _ := m.Registry.Get("a")
	if s := run.Snapshot(); s.SessionFile != "" || s.Status != Done || s.Result != "ok" {
		t.Fatalf("snapshot = %+v", s)
	}
}

func TestRecord_RoundTrip(t *testing.T) {
	var saved []journal.Record

	m := NewManager(NewRegistry(t.TempDir()), settings.Defaults, nil, nil)
	m.Record = func(r journal.Record) { saved = append(saved, r) }

	m.record(&Run{ID: "a", Mode: testMode, Depth: 1, status: Done, result: "found it", Background: true})
	m.record(&Run{ID: "nested", Depth: 2, status: Done})

	if len(saved) != 1 || saved[0].Status != journal.StatusDone || saved[0].Agent.Result != "found it" {
		t.Fatalf("saved = %+v", saved)
	}
}
