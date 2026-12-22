package trufflequota

import (
	"time"
)

// Schedule decides when to fetch: once per interval, never two at once. The zero value is ready; the caller guards it.
type Schedule struct {
	last time.Time
	busy bool
}

// Begin reports whether a fetch should start at now, and if so marks one running.
func (s *Schedule) Begin(now time.Time, interval time.Duration) bool {
	if s.busy || (!s.last.IsZero() && now.Sub(s.last) < interval) {
		return false
	}

	s.busy, s.last = true, now

	return true
}

// End marks the fetch finished.
func (s *Schedule) End() { s.busy = false }

// Reset forgets the last fetch, so the next Begin starts one (a provider switch).
func (s *Schedule) Reset() { s.last = time.Time{} }

const (
	// MinInterval is the shortest time between fetches, whatever the setting says.
	MinInterval = time.Minute
	// DefaultInterval is the time between fetches unless the setting says otherwise.
	DefaultInterval = 5 * time.Minute
)

// Interval is the setting's minutes as a duration: the default for 0, never under MinInterval.
func Interval(minutes int) time.Duration {
	if minutes <= 0 {
		return DefaultInterval
	}

	return max(time.Duration(minutes)*time.Minute, MinInterval)
}
