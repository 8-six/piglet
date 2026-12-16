package engine

import (
	"slices"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-shared/value"
)

// plan is the outcome of one request.
type plan struct {
	Replace     map[int]string    // result message index to placeholder: applied prunes, and fresh ones when allowed
	Removed     map[string]int    // tokens the placeholders in Replace remove, per kind
	Fresh       map[string]string // new prunes by call ID, applied only when Verdict.Apply
	FreshKinds  map[string]string
	FreshTokens int // what the fresh prunes remove
	Tail        int // what their earliest change makes the cache rewrite
	Verdict     verdict
}

func baseReplace(c *conversation, cfg Settings, l *ledger) (map[int]string, map[string]int) {
	replace := map[int]string{}
	removed := map[string]int{}
	protected := cfg.protectedTools()

	for _, x := range c.Calls {
		text, kind, ok := l.get(x.ID)
		if !ok || x.Result < 0 || protected[x.Tool] {
			continue
		}

		replace[x.Result] = text
		removed[kind] += saving(x.Tokens, text)
	}

	return replace, removed
}

// run decides one request: re-apply the applied prunes, find new ones, ask the gate.
//
//nolint:revive // deciding is the request mode: false re-applies applied prunes without asking the gate
func run(c *conversation, s Settings, l *ledger, p profile, m moment, deciding bool, horizon int) plan {
	replace, removed := baseReplace(c, s, l)
	out := plan{
		Replace: replace, Removed: removed, Fresh: map[string]string{}, FreshKinds: map[string]string{},
	}

	if !deciding {
		return out
	}

	first := len(c.Messages)

	for id, r := range find(c, s) {
		if _, _, done := l.get(id); done || l.isRestored(id) {
			continue
		}

		x := c.ByID[id]
		text := placeholder(r)

		out.Fresh[id], out.FreshKinds[id] = text, r.kind()
		out.FreshTokens += saving(x.Tokens, text)
		first = min(first, x.Result)
	}

	for i := first; i < len(c.Tokens); i++ {
		out.Tail += c.Tokens[i]
	}

	out.Verdict = decide(p, m, out.FreshTokens, out.Tail, gateOptions{
		Horizon: horizon, Margin: s.Gate.Margin, WarmPrunes: s.Gate.WarmPrunes,
	})

	if out.Verdict.Apply {
		for id, text := range out.Fresh {
			x := c.ByID[id]
			out.Replace[x.Result] = text
			out.Removed[out.FreshKinds[id]] += saving(x.Tokens, text)
		}
	}

	return out
}

// Request is one model request as PiG is about to send it.
type Request struct {
	Messages        []any
	Model           Model
	CurrentProvider string
	CurrentModel    string
	Window          int
	Host            CompactionSettings
}

// Result is what to do with a request: send Messages when it is not nil, and save Save, Queue and Nudge when they are
// not nil.
type Result struct {
	Messages []any
	Save     *Entry
	Queue    *Queued
	Nudge    *Nudge
}

// Rewrite rewrites the messages of one request. Applied prunes are always re-applied, so the prefix the cache holds
// never changes back; queued compressions apply at free moments and new proposals only when the gate allows them.
//
//nolint:funlen // one request pipeline: queue, growth, gate, persistence and injection
func (s *State) Rewrite(r Request) Result {
	if len(r.Messages) == 0 {
		return Result{}
	}

	cfg := s.cfg.get()
	conv := index(r.Messages)
	prof := resolve(r.Model, s.observedTTLFor(r.Model))
	m := s.moment(r, conv)
	s.CancelPreExpiry()

	queueEntry, queueCleared := s.takeQueueIfFree(conv, cfg, prof, m)

	deciding := s.deciding(cfg)
	_, baseRemoved := baseReplace(conv, cfg, s.ledger)
	effective := max(conv.total()-totalOf(baseRemoved), 0)
	horizon := horizonFor(cfg, effective, s.recordGrowth(effective), r.Window, r.Host)
	out := run(conv, cfg, s.ledger, prof, m, deciding, horizon)

	s.mu.Lock()
	s.prof, s.lastModel = prof, r.Model
	s.window, s.host = r.Window, r.Host

	if deciding {
		s.verdict = out.Verdict
		s.pending, s.pendingToks = len(out.Fresh), out.FreshTokens

		if out.Verdict.Apply {
			s.pending, s.pendingToks = 0, 0
		}
	}

	s.invalidated, s.forced = false, false
	s.mu.Unlock()

	freshApplied := deciding && out.Verdict.Apply && len(out.Fresh) > 0
	freshEntry := s.applyFresh(out, freshApplied)

	var res Result

	if len(queueEntry.Calls) > 0 || len(freshEntry.Calls) > 0 {
		merged := mergeEntries(queueEntry, freshEntry)
		res.Save = &merged
	}

	res.Queue = queueCleared

	if freshApplied {
		if out.Verdict.Warm {
			s.markWarmApply()
		} else {
			s.ledger.noteFreeApply()
		}
	}

	s.ledger.request(out.Removed)

	pruned := prunedCalls(conv, s.ledger, out.Replace)
	contextAfter := max(conv.total()-totalOf(out.Removed), 0)
	newNudge := s.maybeNudge(conv, cfg, contextAfter, s.queueCopy())

	s.mu.Lock()
	s.pruned = pruned
	s.snapshot = snapshotOf(conv)
	s.mu.Unlock()

	if newNudge != nil {
		res.Nudge = newNudge
	}

	if len(out.Replace) > 0 {
		res.Messages = replace(r.Messages, out.Replace)
	}

	return res
}

func (s *State) deciding(cfg Settings) bool {
	s.mu.Lock()
	paused := s.paused
	s.mu.Unlock()

	return cfg.Enabled && !paused
}

//nolint:revive // applied reports whether the gate allowed the fresh prunes in out
func (s *State) applyFresh(out plan, applied bool) Entry {
	if !applied {
		return Entry{}
	}

	return s.ledger.apply(out.Fresh, out.FreshKinds)
}

func mergeEntries(a, b Entry) Entry {
	merged := Entry{
		Calls: map[string]string{}, Kinds: map[string]string{},
		Restored: slices.Concat(a.Restored, b.Restored),
	}

	for id, text := range a.Calls {
		merged.Calls[id] = text
		merged.Kinds[id] = a.Kinds[id]
	}

	for id, text := range b.Calls {
		merged.Calls[id] = text
		merged.Kinds[id] = b.Kinds[id]
	}

	return merged
}

func totalOf(m map[string]int) int {
	total := 0
	for _, n := range m {
		total += n
	}

	return total
}

// takeQueueIfFree applies queued compressions when the cache is cold, invalidated or forced. It returns the saved
// entry and a pointer to the cleared queue when the queue changed.
func (s *State) takeQueueIfFree(conv *conversation, cfg Settings, prof profile, m moment) (Entry, *Queued) {
	queue := s.queueCopy()
	if queue.Count() == 0 || !m.freeFor(prof) {
		return Entry{}, nil
	}

	cleared := Queued{}
	calls, kinds := map[string]string{}, map[string]string{}
	protected := cfg.protectedTools()

	for _, id := range queue.Order {
		text := queue.Calls[id]
		if text == "" || s.ledger.isRestored(id) {
			continue
		}

		if x := conv.ByID[id]; x != nil && (protected[x.Tool] || protectedPath(x.path(), cfg.Protect.Paths)) {
			continue
		}

		if _, _, done := s.ledger.get(id); done {
			continue
		}

		calls[id], kinds[id] = text, queue.Kinds[id]
	}

	var entry Entry
	if len(calls) > 0 {
		entry = s.ledger.apply(calls, kinds)
		s.ledger.noteFreeApply()
	}

	s.setQueue(cleared)

	return entry, &cleared
}

func (s *State) recordGrowth(total int) int {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.lastTotal > 0 {
		delta := total - s.lastTotal
		if delta > 0 {
			s.growthSum += delta
			s.growthCount++
		} else if delta < 0 {
			s.growthSum, s.growthCount = 0, 0
		}
	}

	s.lastTotal = total

	if s.growthCount == 0 {
		return 0
	}

	return s.growthSum / s.growthCount
}

// moment reads the cache state from the conversation: the idle time since the last assistant message and whether the
// model changed since it.
func (s *State) moment(r Request, conv *conversation) moment {
	s.mu.Lock()
	m := moment{Invalidated: s.invalidated, Forced: s.forced}
	s.mu.Unlock()

	currentProvider, currentModel := r.CurrentProvider, r.CurrentModel
	if currentProvider == "" {
		currentProvider = r.Model.Provider
	}

	if currentModel == "" {
		currentModel = r.Model.ID
	}

	for _, raw := range slices.Backward(conv.Messages) {
		msg := object(raw)
		if value.As[string](msg["role"]) != roleAssistant {
			continue
		}

		if ms, ok := number(msg["timestamp"]); ok && ms > 0 {
			at := time.UnixMilli(int64(ms))
			m.Since = s.now().Sub(at)

			s.mu.Lock()
			s.lastAt = at
			s.mu.Unlock()
		}

		provider, name := value.As[string](msg["provider"]), value.As[string](msg["model"])

		if name != "" && (name != currentModel || (provider != "" && provider != currentProvider)) {
			m.Invalidated = true
		}

		break
	}

	return m
}
