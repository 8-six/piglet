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

// recordUsage attributes the real cache miss of a response to a pending warm apply. PiG's cache stats measure a miss
// as the prompt tokens that were not read from cache: min(previous prompt tokens, current prompt tokens) - cacheRead.
// RebuildCost and NetSavings therefore come from session usage instead of a price-table estimate.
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

// ResetUsageBaseline forgets the previous prompt tokens and pending warm apply after a compaction or model change,
// whose prefix is invalidated for reasons unrelated to our warm applies.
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
	sawRequest bool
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

// scanUsage walks a branch's raw entries in order and reads assistant message usage and cache_warm usage entries.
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
				snap.sawRequest = true

				at := parseTime(entry.Message.Timestamp)
				if at.After(snap.lastAt) {
					snap.lastAt = at
				}

				tokens := parseUsage(entry.Message.Usage)
				if tokens.prompt() > 0 {
					snap.prevPrompt = tokens.prompt()
				}

				observeUsageTTL(snap.ttls, entry.Message.Provider, entry.Message.Model, tokens)
			}

		case entryTypeUsage:
			if entry.Kind != usageKindCacheWarm {
				continue
			}

			snap.sawRequest = true

			at := parseTime(entry.Timestamp)
			if at.After(snap.lastAt) {
				snap.lastAt = at
			}

			tokens := parseUsage(entry.Usage)
			if tokens.prompt() > 0 {
				snap.prevPrompt = tokens.prompt()
			}

			observeUsageTTL(snap.ttls, entry.Provider, entry.Model, tokens)

		case entryTypeCompact, entryTypeBranchSum, entryTypeModelChange:
			snap.sawRequest = true
			snap.prevPrompt = 0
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

// ObserveUsage folds the active branch's persisted usage into the live state: cache_warm entries refresh lastAt and
// the observed TTL, and the latest response sets the prompt baseline for real rebuild accounting.
func (s *State) ObserveUsage(raws []json.RawMessage) {
	snap := scanUsage(raws)

	s.mu.Lock()
	defer s.mu.Unlock()

	if snap.lastAt.After(s.lastAt) {
		s.lastAt = snap.lastAt
	}

	maps.Copy(s.ttls, snap.ttls)

	if snap.sawRequest {
		s.prevPrompt = snap.prevPrompt
	}
}
