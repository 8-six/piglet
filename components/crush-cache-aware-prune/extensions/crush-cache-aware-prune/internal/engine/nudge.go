package engine

import (
	"fmt"
	"slices"
	"strings"
)

// Nudge thresholds: context size that starts nudging and the growth since the last nudge that allows another.
const (
	nudgeThreshold = 150_000
	nudgeStep      = 75_000
	nudgeMaxRanges = 3
)

// NudgeCustomType is the custom message type of a compression nudge sent to PiG for the next turn.
const NudgeCustomType = "crush-prune-nudge"

// Nudge is one compression nudge: its text, the context tokens when it was made and its creation time. It is sent
// with deliverAs nextTurn and triggerTurn false, so it never starts a turn and lands at the end of the next prompt.
type Nudge struct {
	Text   string `json:"text"`
	Tokens int    `json:"tokens"` // context tokens when the nudge was made
	At     int64  `json:"at,omitempty"`
}

type nudgeRange struct {
	Turn  int
	IDs   []string
	Total int
	Order int
}

// maybeNudge creates a new compression nudge at a natural boundary when the context is large enough and grew by the
// step since the last nudge.
func (s *State) maybeNudge(conv *conversation, cfg Settings, contextTokens int, queue Queued) *Nudge {
	if !cfg.Compress.Enabled || contextTokens < nudgeThreshold || !naturalBoundary(conv) {
		return nil
	}

	s.mu.Lock()

	last := 0
	if len(s.nudges) > 0 {
		last = s.nudges[len(s.nudges)-1].Tokens
	}
	s.mu.Unlock()

	if last > 0 && contextTokens < last+nudgeStep {
		return nil
	}

	ranges := s.largestRanges(conv, cfg, queue)
	if len(ranges) == 0 {
		return nil
	}

	nudge := Nudge{
		Text: nudgeText(contextTokens, ranges), Tokens: contextTokens, At: s.now().UnixMilli(),
	}

	s.mu.Lock()
	s.nudges = append(s.nudges, nudge)
	s.mu.Unlock()

	return &nudge
}

func naturalBoundary(conv *conversation) bool {
	if len(conv.Messages) == 0 {
		return false
	}

	last := object(conv.Messages[len(conv.Messages)-1])

	return valueAsString(last["role"]) == roleUser
}

func (s *State) largestRanges(conv *conversation, cfg Settings, queue Queued) []nudgeRange {
	protected := cfg.protectedTools()
	queued := queueSet(queue)
	byTurn := map[int]*nudgeRange{}

	for _, x := range conv.Calls {
		if !s.nudgeable(x, cfg, protected, queued) {
			continue
		}

		r := byTurn[x.Turn]
		if r == nil {
			r = &nudgeRange{Turn: x.Turn, Order: x.Order}
			byTurn[x.Turn] = r
		}

		r.IDs = append(r.IDs, x.ID)
		r.Total += x.Tokens
	}

	ranges := make([]nudgeRange, 0, len(byTurn))
	for _, r := range byTurn {
		if r.Total >= cfg.Protect.MinTokens {
			ranges = append(ranges, *r)
		}
	}

	slices.SortFunc(ranges, func(a, b nudgeRange) int {
		if a.Total != b.Total {
			return b.Total - a.Total
		}

		return a.Order - b.Order
	})

	return ranges[:min(len(ranges), nudgeMaxRanges)]
}

func queueSet(q Queued) map[string]bool {
	queued := map[string]bool{}
	for _, id := range q.Order {
		queued[id] = true
	}

	return queued
}

func (s *State) nudgeable(x *call, cfg Settings, protected, queued map[string]bool) bool {
	if x.Result < 0 || protected[x.Tool] || protectedPath(x.path(), cfg.Protect.Paths) || queued[x.ID] {
		return false
	}

	if _, _, done := s.ledger.get(x.ID); done {
		return false
	}

	return !s.ledger.isRestored(x.ID)
}

func nudgeText(contextTokens int, ranges []nudgeRange) string {
	var b strings.Builder

	fmt.Fprintf(&b, "Context is at %s tokens. Use crush_compress on the largest finished tool-output ranges below "+
		"that you no longer need in full; keep every fact you still need in the summary (paths, line numbers, names, "+
		"values, decisions). Do not include edit, write, todo, ask, agent or crush_compress outputs.\n", Short(contextTokens))

	for _, r := range ranges {
		fmt.Fprintf(&b, "- turn %d: %d call(s), %s tokens — %s\n", r.Turn, len(r.IDs), Short(r.Total),
			strings.Join(r.IDs, ", "))
	}

	return strings.TrimRight(b.String(), "\n")
}

func (s *State) nudgesCopy() []Nudge {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.nudges)
}
