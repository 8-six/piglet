package engine

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"
)

func TestPrunedListsTheReplacedCalls(t *testing.T) {
	c, s, p := engineSetup()
	l := newLedger()

	l.apply(map[string]string{"a": "gone"}, map[string]string{"a": kindDuplicate})

	plan := run(c, s, l, p, moment{}, false)

	got := prunedCalls(c, l, plan.Replace)
	want := []Pruned{{ID: "a", Tool: "grep", Target: "x", Kind: kindDuplicate, Turn: 1, Tokens: c.ByID["a"].Tokens}}

	if !slices.Equal(got, want) {
		t.Fatalf("pruned = %+v, want %+v", got, want)
	}
}

func TestUnpruneBringsTheResultBackForGood(t *testing.T) {
	c, s, p := engineSetup()
	st := NewState()

	st.ledger.apply(map[string]string{"a": "gone"}, map[string]string{"a": kindDuplicate})
	st.pruned = prunedCalls(c, st.ledger, run(c, s, st.ledger, p, moment{}, false).Replace)

	e, err := st.Unprune("a")
	if err != nil || !slices.Equal(e.Restored, []string{"a"}) {
		t.Fatalf("unprune = %+v, %v", e, err)
	}

	if len(st.Pruned()) != 0 {
		t.Errorf("the restored call is still listed: %+v", st.Pruned())
	}

	cold := run(c, s, st.ledger, p, moment{Since: time.Hour}, true)
	if len(cold.Replace) != 0 || cold.Fresh["a"] != "" {
		t.Errorf("a restored call was pruned again: %+v", cold)
	}

	_, err = st.Unprune("a")
	if !errors.Is(err, ErrNotPruned) {
		t.Errorf("a second restore = %v, want ErrNotPruned", err)
	}
}

func TestRestoredCallsSurviveAResume(t *testing.T) {
	entry := func(e Entry) json.RawMessage {
		raw, err := json.Marshal(map[string]any{"type": "custom", "customType": EntryType, "data": e})
		if err != nil {
			t.Fatal(err)
		}

		return raw
	}

	st := NewState()
	st.Restore([]json.RawMessage{
		entry(Entry{Calls: map[string]string{"a": "gone"}, Kinds: map[string]string{"a": kindDuplicate}}),
		entry(Entry{Restored: []string{"a"}}),
	})

	if _, _, ok := st.ledger.get("a"); ok || !st.ledger.isRestored("a") {
		t.Error("the restore entry was not replayed after the prune it undoes")
	}
}
