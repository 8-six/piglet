package engine

import (
	"testing"
	"time"
)

//nolint:gocyclo,cyclop // checks every collected figure
func TestFigures_CollectsEverything(t *testing.T) {
	cfg := testSettings(func(s *Settings) {
		s.Compress.Enabled = true
		s.ContextCap.MaxTokens = 250_000
	})
	s := testState(cfg)
	model := Model{Provider: "anthropic", ID: "claude-sonnet-5-5"}
	now := time.Unix(1_700_000_000, 0)

	s.SetClock(func() time.Time { return now })

	s.mu.Lock()
	s.prof = resolve(model, time.Hour)
	s.ttls[modelKey(model.Provider, model.ID)] = time.Hour
	s.lastAt = now
	s.verdict = verdict{
		Apply: true, Warm: true, Reason: "saving passes", Horizon: 10, Removed: 500, Tail: 1000, Margin: 2,
		Saving: 50, Rebuild: 40, Paid: 20,
	}
	s.pending, s.pendingToks = 2, 300
	s.queue = Queued{Order: []string{"a"}, Tokens: 120}
	s.nudges = []Nudge{{Text: "n", Tokens: 150_000, At: now.UnixMilli()}}
	s.compactions, s.preExpiries = 1, 2
	s.mu.Unlock()

	s.ledger.apply(map[string]string{"a": "text", "b": "text"}, map[string]string{"a": kindHand, "b": kindCompress})
	s.ledger.request(map[string]int{kindHand: 80, kindCompress: 40})
	s.ledger.noteWarmApply()
	s.ledger.noteRebuild(20)

	used := 200_000

	f := s.Figures(model, 500_000, &used, CompactionSettings{})
	if !f.Enabled || f.Requests != 1 || f.ProfileName == "" || f.TTL != time.Hour || !f.TTLObserved || !f.Known {
		t.Fatalf("figures identity = %+v", f)
	}

	if f.CacheState != "warm" || f.LastResponseAt != now.UnixMilli() || !f.CapEnabled || f.MaxTokens != 250_000 ||
		!f.CapActive || f.Used != 200_000 || f.Percent != 80 || f.Compactions != 1 || f.PreExpiries != 2 {
		t.Fatalf("figures cache/cap = %+v", f)
	}

	if f.Results[kindHand] != 1 || f.Results[kindCompress] != 1 || f.LastRequest != 120 || f.Tokens != 120 ||
		f.RebuildCost != 20 || f.NetSavings != 100 || f.FreeBatches != 0 || f.WarmBatches != 1 {
		t.Fatalf("figures applied/stats = %+v", f)
	}

	if f.PendingResults != 2 || f.PendingTokens != 300 || f.QueuedCompress != 1 || f.QueuedTokens != 120 ||
		!f.CompressEnabled || f.CompressResults != 1 || f.NudgeCount != 1 || f.LastNudgeTokens != 150_000 {
		t.Fatalf("figures pending/compress/nudge = %+v", f)
	}

	if !f.Apply || !f.Warm || f.Reason != "saving passes" || f.DecisionHorizon != 10 || f.DecisionRemoved != 500 ||
		f.DecisionTail != 1000 || f.DecisionMargin != 2 || f.DecisionSaving != 50 || f.DecisionRebuild != 40 ||
		f.DecisionPaid != 20 {
		t.Fatalf("figures decision = %+v", f)
	}
}

func TestFigures_BeforeAnyRequest(t *testing.T) {
	s := testState(testSettings())
	model := Model{Provider: "anthropic", ID: "claude-sonnet-5-5"}
	host := CompactionSettings{Enabled: true, ReserveTokens: 16_384}

	f := s.Figures(model, 400_000, nil, host)
	if f.ProfileName == "" || f.CacheState != "unknown" || f.MaxTokens != 383_616 || !f.CapActive ||
		f.TTLObserved || f.Used != 0 {
		t.Fatalf("figures = %+v", f)
	}

	empty := testState(Defaults()).Figures(model, 0, nil, host)
	if empty.MaxTokens != 0 || empty.CapActive {
		t.Fatalf("empty figures = %+v", empty)
	}

	// A cached profile for another model must not leak into the report after a model change.
	oldModel := Model{Provider: "anthropic", ID: "claude-opus-5-5"}

	s.mu.Lock()
	s.lastModel, s.prof = oldModel, resolve(oldModel, 0)
	s.mu.Unlock()

	changed := s.Figures(model, 400_000, nil, host)
	want := resolve(model, 0)

	if changed.ProfileName != want.Name || changed.Read != want.Read || changed.Write != want.Write {
		t.Fatalf("stale profile after model change = %+v, want %+v", changed, want)
	}
}

func TestCacheState_WarmOrCold(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	prof := profile{TTL: 5 * time.Minute}

	if state, at := cacheState(prof, time.Time{}, false, now); state != "unknown" || at != 0 {
		t.Fatalf("unknown = %q %d", state, at)
	}

	if state, _ := cacheState(prof, now.Add(-time.Minute), false, now); state != "warm" {
		t.Fatalf("warm = %q", state)
	}

	if state, _ := cacheState(prof, now.Add(-10*time.Minute), false, now); state != "cold" {
		t.Fatalf("cold = %q", state)
	}

	if state, _ := cacheState(prof, now, true, now); state != "invalidated" {
		t.Fatalf("invalidated = %q", state)
	}
}

func TestPruned_AndUnprune(t *testing.T) {
	s := testState(testSettings())
	s.mu.Lock()
	s.pruned = []Pruned{{ID: "a"}, {ID: "b"}}
	s.mu.Unlock()
	s.ledger.apply(map[string]string{"a": "A"}, map[string]string{"a": kindDuplicate})

	if got := s.Pruned(); len(got) != 2 || got[0].ID != "a" {
		t.Fatalf("pruned = %+v", got)
	}

	_, err := s.Unprune("a")
	if err != nil {
		t.Fatal(err)
	}

	if got := s.Pruned(); len(got) != 1 || got[0].ID != "b" {
		t.Fatalf("after unprune = %+v", got)
	}
}

func TestChanged_AndForget(t *testing.T) {
	s := testState(testSettings())

	if !s.Changed([]byte("a")) || s.Changed([]byte("a")) || !s.Changed([]byte("b")) {
		t.Fatal("Changed should compare bytes")
	}

	s.Forget()

	if !s.Changed([]byte("b")) {
		t.Fatal("Forget should force a change")
	}
}

func TestTTLText_DropsTheZeroUnits(t *testing.T) {
	for d, want := range map[time.Duration]string{time.Hour: "1h", 5 * time.Minute: "5m", 90 * time.Second: "1m30s"} {
		if got := ttlText(d); got != want {
			t.Errorf("%v = %q, want %q", d, got, want)
		}
	}
}
