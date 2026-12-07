package engine

import (
	"testing"
	"time"
)

func TestProfiles(t *testing.T) {
	tests := []struct {
		name  string
		m     Model
		ttl   time.Duration
		read  float64
		write float64
		pTTL  time.Duration
		known bool
	}{
		{"bridge opus 5.5", Model{Provider: "claude-bridge", ID: "claude-opus-5-5[1m]"}, 0, 0.05, 2, time.Hour, true},
		{
			"bridge observed 5m",
			Model{Provider: "claude-bridge", ID: "claude-fable-5-2"},
			5 * time.Minute, 0.025, 1.25,
			5 * time.Minute, true,
		},
		{"api sonnet 4.6", Model{Provider: "anthropic", ID: "claude-sonnet-4-6"}, 0, 0.1, 1.25, 5 * time.Minute, true},
		{"api observed 1h", Model{Provider: "anthropic", ID: "claude-haiku-4-5"}, time.Hour, 0.1, 2, time.Hour, true},
		{
			"opencode claude",
			Model{Provider: "opencode", ID: "claude-sonnet-5-5", Input: 2, CacheRead: 0.1, CacheWrite: 2.5},
			0, 0.05, 1.25, 5 * time.Minute, true,
		},
		{
			"opencode-go kimi",
			Model{Provider: "opencode-go", ID: "kimi-k2.6", Input: 0.95, CacheRead: 0.16},
			0, 0.16 / 0.95, 1, time.Hour, true,
		},
		{"unknown", Model{Provider: "x", ID: "y"}, 0, 0.1, 1.25, time.Hour, false},
	}

	near := func(a, b float64) bool { return a-b < 1e-9 && b-a < 1e-9 }

	for _, tt := range tests {
		p := resolve(tt.m, tt.ttl)
		if !near(p.Read, tt.read) || !near(p.Write, tt.write) || p.TTL != tt.pTTL || p.Known != tt.known {
			t.Errorf("%s: got %+v", tt.name, p)
		}
	}
}

func TestObservedTTL(t *testing.T) {
	tests := []struct {
		name     string
		write    int
		write1h  int
		has1h    bool
		want     time.Duration
		wantKnow bool
	}{
		{"1h write", 100, 100, true, time.Hour, true},
		{"write without 1h tokens", 100, 0, true, 5 * time.Minute, true},
		{"no breakdown", 100, 0, false, 0, false},
		{"no write", 0, 0, true, 0, false},
	}

	for _, tt := range tests {
		got, ok := observedTTL(tt.write, tt.write1h, tt.has1h)
		if got != tt.want || ok != tt.wantKnow {
			t.Errorf("%s: %v %v", tt.name, got, ok)
		}
	}
}
