package engine

import (
	"maps"
	"sync"
)

// EntryType and the other custom session entry types persist the extension's state across session restores.
const (
	// EntryType identifies saved pruning batches.
	EntryType = "crush-prune"
	// StatsType identifies cumulative pruning statistics.
	StatsType = "crush-prune:stats"
	// QueueType identifies a saved snapshot of queued compressions.
	QueueType = "crush-prune:queue"
	// NudgeType identifies one immutable context nudge.
	NudgeType = "crush-prune:nudge"
)

// Kinds of prune, for the statistics.
const (
	kindDuplicate  = "duplicate"
	kindSuperseded = "superseded"
	kindFailed     = "failed"
	kindCompress   = "compress"
	kindHand       = "hand"
)

// Entry is one saved batch: the placeholder and the kind per tool call ID, or the calls the user restored, whose
// results go back in full and are never pruned again.
type Entry struct {
	Calls    map[string]string `json:"calls,omitempty"`
	Kinds    map[string]string `json:"kinds,omitempty"`
	Restored []string          `json:"restored,omitempty"`
}

// Stats are cumulative over the session.
type Stats struct {
	Saved       map[string]int `json:"saved"` // token-requests per kind: each request adds what its placeholders removed
	Requests    int            `json:"requests"`
	FreeApplies int            `json:"freeApplies"` // batches applied at a free moment
	WarmApplies int            `json:"warmApplies"` // batches applied while warm
	RebuildCost int            `json:"rebuildCost"` // real cache-miss tokens of warm applies, from session usage
	NetSavings  int            `json:"netSavings"`  // saved token-requests minus real rebuild cost paid
}

func (s Stats) total() int {
	total := 0
	for _, n := range s.Saved {
		total += n
	}

	return total
}

type applied struct{ text, kind string }

// ledger holds the prunes of a session: the applied ones stay applied so the cached prefix never changes back.
type ledger struct {
	mu       sync.Mutex // guards every field
	applied  map[string]applied
	restored map[string]bool // calls the user restored, never pruned again
	stats    Stats
	last     int // tokens removed from the last request
}

func newLedger() *ledger {
	l := &ledger{}
	l.reset()

	return l
}

func (l *ledger) reset() {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.applied, l.restored, l.stats, l.last = map[string]applied{}, map[string]bool{}, Stats{Saved: map[string]int{}}, 0
}

// restore replays saved entries in order, then the latest saved statistics.
func (l *ledger) restore(entries []Entry, saved *Stats) {
	l.mu.Lock()
	defer l.mu.Unlock()

	for _, e := range entries {
		l.add(e)
	}

	if saved != nil {
		l.stats = *saved

		if l.stats.Saved == nil {
			l.stats.Saved = map[string]int{}
		}

		l.stats.NetSavings = l.stats.totalLocked() - l.stats.RebuildCost
	}
}

func (l *ledger) add(e Entry) {
	for id, text := range e.Calls {
		l.applied[id] = applied{text: text, kind: e.Kinds[id]}
	}

	for _, id := range e.Restored {
		delete(l.applied, id)
		l.restored[id] = true
	}
}

// apply records new prunes and returns the entry to save.
func (l *ledger) apply(calls, kinds map[string]string) Entry {
	l.mu.Lock()
	defer l.mu.Unlock()

	e := Entry{Calls: calls, Kinds: kinds}
	l.add(e)

	return e
}

// noteFreeApply records a batch applied outside the request path at a free cache moment.
func (l *ledger) noteFreeApply() {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.stats.FreeApplies++
	l.stats.NetSavings = l.stats.totalLocked() - l.stats.RebuildCost
}

// noteWarmApply records a batch applied while the cache was warm; noteRebuild adds its real response cost once the
// session usage arrives.
func (l *ledger) noteWarmApply() {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.stats.WarmApplies++
	l.stats.NetSavings = l.stats.totalLocked() - l.stats.RebuildCost
}

// noteRebuild adds the real cache-miss tokens of a warm apply's response to the cumulative rebuild cost.
func (l *ledger) noteRebuild(tokens int) {
	if tokens <= 0 {
		return
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	l.stats.RebuildCost += tokens
	l.stats.NetSavings = l.stats.totalLocked() - l.stats.RebuildCost
}

// unprune restores an applied prune and returns the entry to save; ok is false when id is not pruned.
func (l *ledger) unprune(id string) (e Entry, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if _, ok := l.applied[id]; !ok {
		return Entry{}, false
	}

	e = Entry{Restored: []string{id}}
	l.add(e)

	return e, true
}

// isRestored reports a call the user restored.
func (l *ledger) isRestored(id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.restored[id]
}

func (l *ledger) get(id string) (text, kind string, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()

	a, ok := l.applied[id]

	return a.text, a.kind, ok
}

// counts is the number of applied prunes per kind.
func (l *ledger) counts() map[string]int {
	l.mu.Lock()
	defer l.mu.Unlock()

	out := map[string]int{}
	for _, a := range l.applied {
		out[a.kind]++
	}

	return out
}

// request records one request: the tokens removed per kind.
func (l *ledger) request(removed map[string]int) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.stats.Requests++
	l.last = 0

	for kind, n := range removed {
		l.stats.Saved[kind] += n
		l.last += n
	}

	l.stats.NetSavings = l.stats.totalLocked() - l.stats.RebuildCost
}

func (l *ledger) lastRemoved() int {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.last
}

func (l *ledger) snapshot() Stats {
	l.mu.Lock()
	defer l.mu.Unlock()

	s := l.stats
	s.Saved = maps.Clone(l.stats.Saved)

	return s
}

func (s Stats) totalLocked() int {
	total := 0
	for _, n := range s.Saved {
		total += n
	}

	return total
}
