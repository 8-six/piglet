package engine

import (
	"testing"
)

func TestLedgerRestoreAndStats(t *testing.T) {
	l := newLedger()

	l.restore([]Entry{
		{Calls: map[string]string{"a": "y", "b": "z"}, Kinds: map[string]string{"a": kindFailed, "b": kindCompress}},
	}, &Stats{Saved: map[string]int{"duplicate": 10}, Requests: 3})

	if _, kind, ok := l.get("a"); !ok || kind != kindFailed {
		t.Error("kind restored")
	}

	if got := l.counts(); got[kindFailed] != 1 || got[kindCompress] != 1 {
		t.Errorf("counts = %v", got)
	}

	l.request(map[string]int{"failed": 5}, true, false)
	l.request(map[string]int{"failed": 5}, true, true)

	st := l.snapshot()
	if st.Requests != 5 || st.Saved["failed"] != 10 || st.total() != 20 || st.FreeApplies != 1 || st.WarmApplies != 1 ||
		l.lastRemoved() != 5 {
		t.Errorf("stats %+v last %d", st, l.lastRemoved())
	}
}
