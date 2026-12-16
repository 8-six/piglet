package engine

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-shared/value"
)

// CompressTool is the optional tool that replaces earlier outputs with the model's summary.
const CompressTool = "crush_compress"

// ErrCompressArgs reports missing compression IDs or summary.
var ErrCompressArgs = errors.New("tool_call_ids and summary are required")

// ErrNothingCompressible reports a compression request whose IDs were all unknown or protected.
var ErrNothingCompressible = errors.New("nothing compressible")

// Queued is one model compression waiting for a free cache moment, persisted as a session entry.
type Queued struct {
	Order  []string          `json:"order,omitempty"`
	Calls  map[string]string `json:"calls,omitempty"`
	Kinds  map[string]string `json:"kinds,omitempty"`
	Tokens int               `json:"tokens,omitempty"` // net tokens the queued compression will remove
}

// Count is the queued tool call count.
func (q Queued) Count() int { return len(q.Order) }

func (q Queued) clone() Queued {
	return Queued{
		Order: slices.Clone(q.Order), Calls: cloneMap(q.Calls), Kinds: cloneMap(q.Kinds), Tokens: q.Tokens,
	}
}

func cloneMap(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	maps.Copy(out, m)

	return out
}

// Ignored is a requested compression ID that could not be compressed, with the reason shown to the model.
type Ignored struct {
	ID     string
	Reason string
}

// CompressResult is the outcome of one crush_compress call.
type CompressResult struct {
	Applied  int
	Queued   int
	Ignored  []Ignored
	Entry    *Entry
	Queue    *Queued // non-nil when the queued set changed
	Net      int
	Required float64
	Warm     bool
	Reason   string
}

// Compress records the replacement of the named tool outputs by the model's summary. It validates IDs against the last
// request, applies accepted output immediately at a free moment or when the warm-cache formula passes, and otherwise
// queues it for the next free moment.
func (s *State) Compress(model Model, params map[string]any) (CompressResult, error) {
	return s.compressAt(model, params, s.now())
}

// SummaryWeight weights summary tokens in the warm-cache acceptance formula.
const summaryWeight = 5

//nolint:funlen // one flow: parse, validate IDs, price, apply or queue
func (s *State) compressAt(model Model, params map[string]any, now time.Time) (CompressResult, error) {
	summary := strings.TrimSpace(value.As[string](params["summary"]))

	var requested []string

	for _, v := range list(params["tool_call_ids"]) {
		if id := value.As[string](v); id != "" {
			requested = append(requested, id)
		}
	}

	if len(requested) == 0 || summary == "" {
		return CompressResult{}, ErrCompressArgs
	}

	cfg := s.cfg.get()
	snap := s.snapshotCopy()
	queue := s.queueCopy()

	eligible, ignored := s.compressible(requested, snap, cfg, queue)
	if len(eligible) == 0 {
		return CompressResult{Ignored: ignored}, fmt.Errorf("%w: %s", ErrNothingCompressible, explainIgnored(ignored))
	}

	calls, kinds := compressTexts(eligible, summary)

	net, tailAfter, replacementTokens := compressNumbers(snap, eligible, calls)
	if net < cfg.Protect.MinTokens {
		msg := fmt.Sprintf("saving %d tokens is below minTokens %d", net, cfg.Protect.MinTokens)
		if len(ignored) > 0 {
			msg += "; " + explainIgnored(ignored)
		}

		return CompressResult{Ignored: ignored}, fmt.Errorf("%w: %s", ErrNothingCompressible, msg)
	}

	prof := resolve(model, s.observedTTLFor(model))
	m := s.compressMoment(now)
	window, host := s.contextCapInputs()
	horizon := horizonFor(cfg, snap.Total, s.growthAverage(), window, host)
	result := CompressResult{Ignored: ignored, Net: net, Required: float64(cfg.Protect.MinTokens)}

	if m.freeFor(prof) {
		entry := s.ledger.apply(calls, kinds)
		s.ledger.noteFreeApply()

		result.Applied, result.Entry, result.Reason = len(eligible), &entry, "applied at a free cache moment"

		return result, nil
	}

	required := compressRequired(prof, horizon, cfg.Protect.MinTokens, replacementTokens, tailAfter)
	result.Required = required

	if float64(net) >= required {
		entry := s.ledger.apply(calls, kinds)
		s.markWarmApply()

		result.Applied, result.Entry, result.Warm = len(eligible), &entry, true
		result.Reason = fmt.Sprintf("warm cache: saving %d >= required %.0f token-equivalents", net, required)

		return result, nil
	}

	next := queue.clone()
	if next.Calls == nil {
		next.Calls, next.Kinds = map[string]string{}, map[string]string{}
	}

	for _, id := range orderedIDs(eligible) {
		next.Order = append(next.Order, id)
		next.Calls[id] = calls[id]
		next.Kinds[id] = kinds[id]
	}

	next.Tokens += net
	result.Queued = len(eligible)
	result.Queue, result.Reason = &next, fmt.Sprintf(
		"warm cache: saving %d < required %.0f token-equivalents; queued for the next free moment", net, required)

	s.setQueue(next)

	return result, nil
}

func (s *State) compressible(requested []string, snap *snapshot, cfg Settings, queue Queued) ([]callInfo, []Ignored) {
	protected := cfg.protectedTools()
	seen := map[string]bool{}
	queued := map[string]bool{}

	for _, id := range queue.Order {
		queued[id] = true
	}

	var eligible []callInfo

	var ignored []Ignored

	for _, id := range requested {
		if seen[id] {
			ignored = append(ignored, Ignored{ID: id, Reason: "listed more than once"})

			continue
		}

		seen[id] = true

		info, ok := snap.ByID[id]

		switch {
		case !ok || info.Result < 0:
			ignored = append(ignored, Ignored{ID: id, Reason: "unknown tool call"})
		case protected[info.Tool] || protectedPath(info.Target, cfg.Protect.Paths):
			ignored = append(ignored, Ignored{ID: id, Reason: "protected tool or path"})
		case queued[id]:
			ignored = append(ignored, Ignored{ID: id, Reason: "already queued"})
		case s.ledger.isRestored(id):
			ignored = append(ignored, Ignored{ID: id, Reason: "restored by the user"})
		default:
			if _, _, done := s.ledger.get(id); done {
				ignored = append(ignored, Ignored{ID: id, Reason: "already pruned"})

				continue
			}

			eligible = append(eligible, info)
		}
	}

	slices.SortFunc(eligible, func(a, b callInfo) int { return a.Order - b.Order })

	return eligible, ignored
}

func orderedIDs(eligible []callInfo) []string {
	ids := make([]string, 0, len(eligible))
	for _, info := range eligible {
		ids = append(ids, info.ID)
	}

	return ids
}

func compressTexts(eligible []callInfo, summary string) (calls, kinds map[string]string) {
	first := eligible[0].ID
	calls = map[string]string{first: "[Compressed by the model. Summary of this and later outputs:]\n" + summary}
	kinds = map[string]string{first: kindCompress}

	for _, info := range eligible[1:] {
		calls[info.ID] = fmt.Sprintf("[Compressed by the model; see the summary in the output of %s.]", first)
		kinds[info.ID] = kindCompress
	}

	return calls, kinds
}

func compressNumbers(snap *snapshot, eligible []callInfo, calls map[string]string) (net, tailAfter, replacement int) {
	results, earliest := 0, snap.Messages

	for _, info := range eligible {
		results += info.Tokens
		earliest = min(earliest, info.Result)
		replacement += estimateText(calls[info.ID])
	}

	tail := 0
	for _, n := range snap.Tokens[earliest:] {
		tail += n
	}

	return results - replacement, max(0, tail-results+replacement), replacement
}

// compressRequired is the minimum net saving for a warm-cache compression:
//
//	R - s >= max(minTokens, (5s + write*(T - R + s)) / (read*H))
//
// where R is the original result tokens, s the replacement tokens, T the tail tokens from the earliest change, and H
// the horizon. A cold cache or an invalidation overrides the formula and only requires minTokens.
func compressRequired(p profile, horizon, minTokens, s, tailAfter int) float64 {
	denom := p.Read * float64(horizon)
	if denom <= 0 {
		return math.Inf(1)
	}

	formula := (summaryWeight*float64(s) + p.Write*float64(tailAfter)) / denom

	return math.Max(float64(minTokens), formula)
}

func explainIgnored(ignored []Ignored) string {
	if len(ignored) == 0 {
		return "no tool call IDs were given"
	}

	parts := make([]string, 0, len(ignored))
	for _, item := range ignored {
		parts = append(parts, item.ID+" ("+item.Reason+")")
	}

	return "ignored: " + strings.Join(parts, ", ")
}

func (s *State) compressMoment(now time.Time) moment {
	s.mu.Lock()
	defer s.mu.Unlock()

	m := moment{Invalidated: s.invalidated, Forced: s.forced}
	if !s.lastAt.IsZero() {
		m.Since = max(now.Sub(s.lastAt), 0)
	}

	return m
}

func (s *State) snapshotCopy() *snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.snapshot
}

func (s *State) queueCopy() Queued {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.queue.clone()
}

func (s *State) setQueue(q Queued) {
	s.mu.Lock()
	s.queue = q.clone()
	s.mu.Unlock()
}

func (s *State) growthAverage() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.growthCount == 0 {
		return 0
	}

	return s.growthSum / s.growthCount
}

func (s *State) contextCapInputs() (int, CompactionSettings) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.window, s.host
}

// FlushQueue applies the queued compressions at a settled free moment (cold cache, invalidated prefix or /prune now)
// and clears the queue. It returns the saved entry and cleared queue snapshot, or nil when the queue is empty or the
// cache is still warm.
func (s *State) FlushQueue(model Model, now time.Time) (*Entry, *Queued) {
	queue := s.queueCopy()
	if queue.Count() == 0 {
		return nil, nil
	}

	prof := resolve(model, s.observedTTLFor(model))
	if !s.compressMoment(now).freeFor(prof) {
		return nil, nil
	}

	calls, kinds := s.selectQueued(queue, s.cfg.get(), s.snapshotCopy())
	cleared := Queued{}

	var entry *Entry

	if len(calls) > 0 {
		e := s.ledger.apply(calls, kinds)
		s.ledger.noteFreeApply()

		entry = &e
	}

	s.setQueue(cleared)

	return entry, &cleared
}

func (s *State) selectQueued(queue Queued, cfg Settings, snap *snapshot) (calls, kinds map[string]string) {
	protected := cfg.protectedTools()
	calls, kinds = map[string]string{}, map[string]string{}

	for _, id := range queue.Order {
		text := queue.Calls[id]
		if text == "" || s.ledger.isRestored(id) {
			continue
		}

		if snap != nil {
			if info, ok := snap.ByID[id]; ok &&
				(protected[info.Tool] || protectedPath(info.Target, cfg.Protect.Paths)) {
				continue
			}
		}

		if _, _, done := s.ledger.get(id); done {
			continue
		}

		calls[id], kinds[id] = text, queue.Kinds[id]
	}

	return calls, kinds
}
