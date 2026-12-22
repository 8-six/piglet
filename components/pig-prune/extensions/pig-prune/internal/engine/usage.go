package engine

import (
	"encoding/json"
	"maps"
	"time"
)

const (
	entryTypeMessage     = "message"
	entryTypeUsage       = "usage"
	entryTypeCompact     = "compaction"
	entryTypeBranchSum   = "branch_summary"
	entryTypeModelChange = "model_change"

	usageKindCacheWarm = "cache_warm"
)

// usageTokens is the real token accounting of one provider response or usage entry.
type usageTokens struct {
	Input, CacheRead, CacheWrite int
	CacheWrite1h                 int
	Has1h                        bool
}

func parseUsage(raw map[string]any) usageTokens {
	input, _ := number(raw["input"])
	read, _ := number(raw["cacheRead"])
	write, _ := number(raw["cacheWrite"])
	write1h, has1h := number(raw["cacheWrite1h"])

	return usageTokens{
		Input: int(input), CacheRead: int(read), CacheWrite: int(write),
		CacheWrite1h: int(write1h), Has1h: has1h,
	}
}

func (u usageTokens) prompt() int { return u.Input + u.CacheRead + u.CacheWrite }

func (u usageTokens) observedTTL() (time.Duration, bool) {
	return observedTTL(u.CacheWrite, u.CacheWrite1h, u.Has1h)
}

// recordUsage measures the real cache miss after a warm apply, as PiG does: min(previous, current prompt tokens) -
// cacheRead.
func (s *State) recordUsage(tokens usageTokens) {
	prompt := tokens.prompt()
	if prompt <= 0 {
		return
	}

	s.mu.Lock()
	pending, previous := s.warmPending, s.prevPrompt
	s.warmPending = false
	s.prevPrompt = prompt
	s.mu.Unlock()

	if !pending {
		return
	}

	limit := prompt
	if previous > 0 && previous < limit {
		limit = previous
	}

	if missed := limit - tokens.CacheRead; missed > 0 {
		s.ledger.noteRebuild(missed)
	}
}

// markWarmApply records a warm apply and leaves the next response's real cache miss to recordUsage.
func (s *State) markWarmApply() {
	s.ledger.noteWarmApply()

	s.mu.Lock()
	s.warmPending = true
	s.mu.Unlock()
}

// ResetUsageBaseline drops the previous usage after a compaction or model change.
func (s *State) ResetUsageBaseline() {
	s.mu.Lock()
	s.prevPrompt, s.warmPending = 0, false
	s.mu.Unlock()
}

// usageSnapshot is what a branch's persisted usage tells about the last response and observed TTLs.
type usageSnapshot struct {
	lastAt     time.Time
	prevPrompt int
	ttls       map[string]time.Duration
	setPrompt  bool // the entries give or reset prevPrompt
}

type branchMessage struct {
	Role      string          `json:"role"`
	Timestamp json.RawMessage `json:"timestamp"`
	Provider  string          `json:"provider"`
	Model     string          `json:"model"`
	Usage     map[string]any  `json:"usage"`
}

type branchEntry struct {
	Type      string          `json:"type"`
	Timestamp json.RawMessage `json:"timestamp"`
	Kind      string          `json:"kind"`
	Provider  string          `json:"provider"`
	Model     string          `json:"model"`
	Usage     map[string]any  `json:"usage"`
	Message   branchMessage   `json:"message"`
}

// scanUsage reads message and cache_warm usage from a branch.
//
//nolint:gocognit,cyclop // one pass over assistant messages, cache_warm entries and cache invalidations
func scanUsage(raws []json.RawMessage) usageSnapshot {
	snap := usageSnapshot{ttls: map[string]time.Duration{}}

	for _, raw := range raws {
		var entry branchEntry
		if json.Unmarshal(raw, &entry) != nil {
			continue
		}

		switch entry.Type {
		case entryTypeMessage:
			if entry.Message.Role == roleAssistant {
				at := parseTime(entry.Message.Timestamp)
				if at.After(snap.lastAt) {
					snap.lastAt = at
				}

				tokens := parseUsage(entry.Message.Usage)
				if tokens.prompt() > 0 {
					snap.prevPrompt, snap.setPrompt = tokens.prompt(), true
				}

				observeUsageTTL(snap.ttls, entry.Message.Provider, entry.Message.Model, tokens)
			}

		case entryTypeUsage:
			if entry.Kind != usageKindCacheWarm {
				continue
			}

			at := parseTime(entry.Timestamp)
			if at.After(snap.lastAt) {
				snap.lastAt = at
			}

			tokens := parseUsage(entry.Usage)
			if tokens.prompt() > 0 {
				snap.prevPrompt, snap.setPrompt = tokens.prompt(), true
			}

			observeUsageTTL(snap.ttls, entry.Provider, entry.Model, tokens)

		case entryTypeCompact, entryTypeBranchSum, entryTypeModelChange:
			snap.prevPrompt, snap.setPrompt = 0, true
		default:
		}
	}

	return snap
}

func observeUsageTTL(ttls map[string]time.Duration, provider, model string, tokens usageTokens) {
	if ttl, ok := tokens.observedTTL(); ok && model != "" {
		ttls[modelKey(provider, model)] = ttl
	}
}

func parseTime(raw json.RawMessage) time.Time {
	if len(raw) == 0 {
		return time.Time{}
	}

	var text string
	if json.Unmarshal(raw, &text) == nil {
		at, err := time.Parse(time.RFC3339Nano, text)
		if err == nil {
			return at
		}

		return time.Time{}
	}

	var ms float64
	if json.Unmarshal(raw, &ms) == nil && ms > 0 {
		return time.UnixMilli(int64(ms))
	}

	return time.Time{}
}

// ObserveUsage applies the branch's usage to the state.
func (s *State) ObserveUsage(raws []json.RawMessage) {
	snap := scanUsage(raws)

	s.mu.Lock()
	defer s.mu.Unlock()

	if snap.lastAt.After(s.lastAt) {
		s.lastAt = snap.lastAt
	}

	maps.Copy(s.ttls, snap.ttls)

	if snap.setPrompt {
		s.prevPrompt = snap.prevPrompt
	}
}
