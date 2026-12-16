package engine

import "time"

// CacheWarming is PiG's cacheWarming mode: off, streaming (only during runs) or idle (also between runs). PiG defaults
// to idle, and while idle it refreshes the prompt cache itself and records cache_warm usage entries.
type CacheWarming string

// The PiG cacheWarming modes.
const (
	CacheWarmingOff       CacheWarming = "off"
	CacheWarmingStreaming CacheWarming = "streaming"
	CacheWarmingIdle      CacheWarming = "idle"
)

// PiGCacheWarming reads PiG's effective cacheWarming mode. An absent or invalid value defaults to idle, as PiG's
// GetCacheWarmingMode does; a failed settings read also keeps idle so pre-expiry stays off rather than racing PiG.
func PiGCacheWarming(all map[string]any, readErr error) CacheWarming {
	if readErr != nil {
		return CacheWarmingIdle
	}

	mode, _ := all["cacheWarming"].(string)

	switch CacheWarming(mode) {
	case CacheWarmingOff, CacheWarmingStreaming, CacheWarmingIdle:
		return CacheWarming(mode)
	default:
		return CacheWarmingIdle
	}
}

// warmsIdle reports whether PiG keeps an idle prompt cache warm in this mode. The streaming mode stops at settle, so
// pre-expiry compaction can still act while idle there.
func (m CacheWarming) warmsIdle() bool { return m == CacheWarmingIdle }

// Pre-expiry compaction thresholds: context size that qualifies and how long before the cache TTL expires to compact.
const (
	preExpiryThreshold = 200_000
	preExpiryLead      = 6 * time.Minute
)

// PreExpiry describes a scheduled pre-expiry compaction; Gen identifies the schedule so activity can cancel it.
type PreExpiry struct {
	Gen   int
	Due   time.Time
	Delay time.Duration
}

// PreExpiryStart is a pre-expiry compaction to run.
type PreExpiryStart struct {
	Tokens int
	TTL    time.Duration
}

type preExpiryState struct {
	active bool
	gen    int
	due    time.Time
	ttl    time.Duration
}

// SchedulePreExpiry schedules a compaction when the context is above 200k and the run is idle: six minutes before
// the resolved cache TTL expires, using the same profile resolution as the gate. It returns false when PiG idles its
// own cache warmer (cacheWarming idle), so the two do not race before expiry. A false result means nothing is due, the
// cache has already expired or PiG keeps it warm itself.
func (s *State) SchedulePreExpiry(
	model Model, now time.Time, contextTokens int, warming CacheWarming,
) (PreExpiry, bool) {
	if contextTokens <= preExpiryThreshold || warming.warmsIdle() {
		return PreExpiry{}, false
	}

	prof := resolve(model, s.observedTTLFor(model))
	if prof.TTL <= 0 {
		return PreExpiry{}, false
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.capping || s.lastAt.IsZero() {
		return PreExpiry{}, false
	}

	expire := s.lastAt.Add(prof.TTL)
	if !now.Before(expire) {
		return PreExpiry{}, false
	}

	due := expire.Add(-preExpiryLead)
	if !due.After(now) {
		return PreExpiry{}, false // the TTL is no longer than the lead, so no moment before expiry remains
	}

	s.preExpiry.gen++
	s.preExpiry.active = true
	s.preExpiry.due = due
	s.preExpiry.ttl = prof.TTL

	return PreExpiry{Gen: s.preExpiry.gen, Due: due, Delay: max(due.Sub(now), 0)}, true
}

// CancelPreExpiry cancels any scheduled pre-expiry compaction; any session activity calls it.
func (s *State) CancelPreExpiry() {
	s.mu.Lock()
	s.preExpiry.gen++
	s.preExpiry.active = false
	s.mu.Unlock()
}

// BeginPreExpiry starts a scheduled compaction if its generation still matches, the due time has come, the context
// is still above 200k, no other compaction runs, and allowed (PiG's compaction settings, fail-closed) permits it.
func (s *State) BeginPreExpiry(
	gen int, now time.Time, contextTokens int, allowed func() bool,
) (PreExpiryStart, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	p := s.preExpiry
	if !p.active || p.gen != gen || contextTokens <= preExpiryThreshold || now.Before(p.due) || s.capping {
		return PreExpiryStart{}, false
	}

	if allowed != nil && !allowed() {
		p.gen++
		s.preExpiry = p

		return PreExpiryStart{}, false
	}

	p.active = false
	p.gen++
	s.preExpiry = p
	s.capping = true
	s.preExpiries++

	return PreExpiryStart{Tokens: contextTokens, TTL: p.ttl}, true
}

// PreExpiryPending reports whether a pre-expiry compaction is scheduled.
func (s *State) PreExpiryPending() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.preExpiry.active
}
