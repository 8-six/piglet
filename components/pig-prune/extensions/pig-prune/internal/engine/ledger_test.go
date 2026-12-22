package engine

import "testing"

//nolint:cyclop // checks apply, get, counts and unprune
func TestLedger_ApplyGetUnprune(t *testing.T) {
	l := newLedger()
	entry := l.apply(map[string]string{"a": "A", "b": "B"}, map[string]string{"a": kindDuplicate, "b": kindHand})

	if entry.Calls["a"] != "A" || entry.Kinds["b"] != kindHand {
		t.Fatalf("entry = %+v", entry)
	}

	if text, kind, ok := l.get("a"); !ok || text != "A" || kind != kindDuplicate {
		t.Fatalf("get = %q %q %v", text, kind, ok)
	}

	if counts := l.counts(); counts[kindDuplicate] != 1 || counts[kindHand] != 1 {
		t.Fatalf("counts = %v", counts)
	}

	restored, ok := l.unprune("a")
	if !ok || len(restored.Restored) != 1 || restored.Restored[0] != "a" {
		t.Fatalf("unprune = %+v %v", restored, ok)
	}

	if _, ok := l.unprune("a"); ok {
		t.Fatal("second unprune should fail")
	}

	if !l.isRestored("a") {
		t.Fatal("a should be marked restored")
	}

	if _, _, ok := l.get("a"); ok {
		t.Fatal("a should not be applied after unprune")
	}
}

//nolint:cyclop // checks request stats, restore and recomputed savings
func TestLedger_RequestStatsAndRestore(t *testing.T) {
	l := newLedger()
	l.request(map[string]int{kindDuplicate: 100, kindHand: 20})
	l.noteWarmApply()
	l.noteRebuild(30)
	l.noteRebuild(-5)
	l.request(map[string]int{kindCompress: 50})

	st := l.snapshot()
	if st.Requests != 2 || st.Saved[kindDuplicate] != 100 || st.Saved[kindHand] != 20 || st.Saved[kindCompress] != 50 {
		t.Fatalf("stats = %+v", st)
	}

	if st.WarmApplies != 1 || st.FreeApplies != 0 || st.RebuildCost != 30 || st.NetSavings != 140 {
		t.Fatalf("apply stats = %+v", st)
	}

	if l.lastRemoved() != 50 {
		t.Fatalf("last removed = %d", l.lastRemoved())
	}

	l.noteFreeApply()

	if got := l.snapshot(); got.FreeApplies != 1 || got.NetSavings != 140 {
		t.Fatalf("free apply stats = %+v", got)
	}

	l2 := newLedger()
	l2.restore([]Entry{
		{Calls: map[string]string{"a": "A"}, Kinds: map[string]string{"a": kindDuplicate}},
		{Calls: map[string]string{"b": "B"}, Kinds: map[string]string{"b": kindHand}},
		{Restored: []string{"a"}},
	}, &st)

	if _, _, ok := l2.get("a"); ok {
		t.Fatal("restored call a should not be applied")
	}

	if !l2.isRestored("a") {
		t.Fatal("restored call a should stay restored")
	}

	if text, kind, ok := l2.get("b"); !ok || text != "B" || kind != kindHand {
		t.Fatalf("restored b = %q %q %v", text, kind, ok)
	}

	if got := l2.snapshot(); got.Requests != 2 || got.NetSavings != 140 || got.Saved[kindHand] != 20 {
		t.Fatalf("restored stats = %+v", got)
	}

	l3 := newLedger()
	l3.restore(nil, &Stats{Saved: map[string]int{kindDuplicate: 10}})

	if got := l3.snapshot(); got.NetSavings != 10 {
		t.Fatalf("net savings recomputed = %+v", got)
	}
}

func TestLedger_Reset(t *testing.T) {
	l := newLedger()
	l.apply(map[string]string{"a": "A"}, map[string]string{"a": kindDuplicate})
	l.request(map[string]int{kindDuplicate: 10})
	l.reset()

	if len(l.counts()) != 0 || l.lastRemoved() != 0 || l.snapshot().Requests != 0 || l.isRestored("a") {
		t.Fatalf("reset ledger = %+v", l.snapshot())
	}
}
