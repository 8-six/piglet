//nolint:goconst // test fixtures repeat literal keys, model names and tool names
package engine

import (
	"os"
	"testing"
	"time"
)

func preExpiryStateAt(t *testing.T, at time.Time, model Model, ttl time.Duration) *State {
	t.Helper()

	s := testState(Defaults())
	s.mu.Lock()

	s.lastAt = at
	if ttl > 0 {
		s.ttls[modelKey(model.Provider, model.ID)] = ttl
	}
	s.mu.Unlock()

	return s
}

func TestSchedulePreExpiryThresholdAndIdle(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	model := Model{Provider: "claude", ID: "claude-opus-5-5"}

	s := preExpiryStateAt(t, now, model, 0)

	if _, ok := s.SchedulePreExpiry(model, now, 200_000, CacheWarmingOff); ok {
		t.Fatal("context at threshold must not schedule")
	}

	pre, ok := s.SchedulePreExpiry(model, now, 200_001, CacheWarmingOff)
	if !ok || !pre.Due.After(now) {
		t.Fatalf("pre = %+v %v", pre, ok)
	}

	if !s.PreExpiryPending() {
		t.Fatal("should be pending")
	}

	noResponse := testState(Defaults())
	if _, ok := noResponse.SchedulePreExpiry(model, now, 300_000, CacheWarmingOff); ok {
		t.Fatal("no last response must not schedule")
	}

	s.mu.Lock()
	s.capping = true
	s.mu.Unlock()

	if _, ok := s.SchedulePreExpiry(model, now, 300_000, CacheWarmingOff); ok {
		t.Fatal("capping must not schedule")
	}
}

func TestSchedulePreExpiryUsesResolvedTTL(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	model := Model{Provider: "anthropic", ID: "claude-sonnet-5-5"}

	// Default 5m TTL is shorter than the six-minute lead, so no moment before expiry remains.
	short := preExpiryStateAt(t, now.Add(-time.Minute), model, 0)
	if pre, ok := short.SchedulePreExpiry(model, now, 250_000, CacheWarmingOff); ok {
		t.Fatalf("short ttl should not schedule: %+v", pre)
	}

	// Observed 1h TTL: due at last response + 1h - 6m = 54m after the response.
	long := preExpiryStateAt(t, now.Add(-time.Minute), model, time.Hour)

	pre, ok := long.SchedulePreExpiry(model, now, 250_000, CacheWarmingOff)
	if !ok || !pre.Due.Equal(now.Add(-time.Minute).Add(54*time.Minute)) {
		t.Fatalf("long ttl pre = %+v %v", pre, ok)
	}

	if pre.Delay != 53*time.Minute {
		t.Fatalf("delay = %s", pre.Delay)
	}

	expired := preExpiryStateAt(t, now.Add(-time.Hour), model, 0)
	if _, ok := expired.SchedulePreExpiry(model, now, 250_000, CacheWarmingOff); ok {
		t.Fatal("expired cache must not schedule pre-expiry")
	}
}

//nolint:cyclop // checks cancel, generation, due time, allowed and start
func TestPreExpiryCancelAndBegin(t *testing.T) {
	now := time.Unix(2_000_000, 0)
	model := Model{Provider: "claude", ID: "claude-opus-5-5"}
	s := preExpiryStateAt(t, now, model, 0)

	pre, ok := s.SchedulePreExpiry(model, now, 250_000, CacheWarmingOff)
	if !ok {
		t.Fatal("schedule failed")
	}

	s.CancelPreExpiry()

	if s.PreExpiryPending() {
		t.Fatal("cancel should clear pending")
	}

	if _, ok := s.BeginPreExpiry(pre.Gen, pre.Due, 250_000, func() bool { return true }); ok {
		t.Fatal("cancelled generation must not start")
	}

	again, ok := s.SchedulePreExpiry(model, now, 250_000, CacheWarmingOff)
	if !ok {
		t.Fatal("second schedule failed")
	}

	if _, ok := s.BeginPreExpiry(again.Gen, now, 250_000, func() bool { return true }); ok {
		t.Fatal("must not start before due")
	}

	if _, ok := s.BeginPreExpiry(again.Gen, again.Due, 250_000, func() bool { return false }); ok {
		t.Fatal("allowed false must not start")
	}

	third, ok := s.SchedulePreExpiry(model, now, 250_000, CacheWarmingOff)
	if !ok {
		t.Fatal("third schedule failed")
	}

	start, ok := s.BeginPreExpiry(third.Gen, third.Due, 250_000, func() bool { return true })
	if !ok || start.Tokens != 250_000 || start.TTL != time.Hour {
		t.Fatalf("start = %+v %v", start, ok)
	}

	if s.PreExpiryPending() {
		t.Fatal("started schedule should no longer be pending")
	}

	if _, ok := s.BeginPreExpiry(third.Gen, third.Due, 250_000, func() bool { return true }); ok {
		t.Fatal("same generation must not start twice")
	}

	if got := s.Figures(model, 500_000, nil, CompactionSettings{}); !got.Compacting || got.PreExpiries != 1 {
		t.Fatalf("figures = %+v", got)
	}

	s.EndCap()
}

func TestCacheWarmingModesAndPreExpiry(t *testing.T) {
	tests := []struct {
		name     string
		all      map[string]any
		err      error
		want     CacheWarming
		schedule bool
	}{
		{name: "absent defaults idle", all: map[string]any{}, want: CacheWarmingIdle, schedule: false},
		{name: "off allows pre-expiry", all: map[string]any{"cacheWarming": "off"}, want: CacheWarmingOff, schedule: true},
		{
			name: "streaming stops at settle", all: map[string]any{"cacheWarming": "streaming"},
			want: CacheWarmingStreaming, schedule: true,
		},
		{
			name: "idle skips pre-expiry", all: map[string]any{"cacheWarming": "idle"}, want: CacheWarmingIdle,
			schedule: false,
		},
		{
			name: "invalid defaults idle", all: map[string]any{"cacheWarming": "sometimes"}, want: CacheWarmingIdle,
			schedule: false,
		},
		{name: "read error defaults idle", err: os.ErrPermission, all: nil, want: CacheWarmingIdle, schedule: false},
	}

	now := time.Unix(3_000_000, 0)
	model := Model{Provider: "claude", ID: "claude-opus-5-5"}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mode := PiGCacheWarming(tt.all, tt.err)
			if mode != tt.want {
				t.Fatalf("mode = %q, want %q", mode, tt.want)
			}

			s := preExpiryStateAt(t, now, model, 0)

			_, ok := s.SchedulePreExpiry(model, now, 250_000, mode)
			if ok != tt.schedule {
				t.Fatalf("schedule = %v, want %v", ok, tt.schedule)
			}
		})
	}
}
