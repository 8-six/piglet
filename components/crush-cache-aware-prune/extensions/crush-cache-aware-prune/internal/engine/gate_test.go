//nolint:goconst // test fixtures repeat literal keys, model names and tool names
package engine

import (
	"testing"
	"time"
)

func gateOpts() gateOptions { return gateOptions{Horizon: 10, Margin: 2, WarmPrunes: true} }

func near(a, b float64) bool { return a-b < 1e-9 && b-a < 1e-9 }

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
		{
			"bridge subscription 1h default",
			Model{Provider: "claude", ID: "claude-opus-5-5[1m]"},
			0, 0.025, 1.25, time.Hour, true,
		},
		{
			"bridge subscription observed 5m keeps fixed write",
			Model{Provider: "claude", ID: "claude-fable-5-2"},
			5 * time.Minute, 0.025, 1.25, 5 * time.Minute, true,
		},
		{
			"bridge subscription observed 1h",
			Model{Provider: "claude", ID: "claude-opus-5-5"},
			time.Hour, 0.025, 1.25, time.Hour, true,
		},
		{"paid api sonnet 4.6", Model{Provider: "anthropic", ID: "claude-sonnet-4-6"}, 0, 0.1, 1.25, 5 * time.Minute, true},
		{
			"paid api observed 1h",
			Model{Provider: "anthropic", ID: "claude-haiku-4-5"},
			time.Hour, 0.1, 2, time.Hour, true,
		},
		{
			"paid fable read", Model{Provider: "anthropic", ID: "claude-fable-5-2"}, 0, 0.025, 1.25, 5 * time.Minute, true,
		},
		{
			"opencode claude uses paid table",
			Model{Provider: "opencode", ID: "claude-sonnet-5-5"},
			0, 0.05, 1.25, 5 * time.Minute, true,
		},
		{
			"registry prices",
			Model{Provider: "opencode-go", ID: "kimi-k2.6", Input: 0.95, CacheRead: 0.16},
			0, 0.16 / 0.95, 1, time.Hour, true,
		},
		{"unknown", Model{Provider: "x", ID: "y"}, 0, 0.1, 1.25, time.Hour, false},
	}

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

func TestDynamicHorizon(t *testing.T) {
	tests := []struct {
		name               string
		cap, context, grow int
		fallback           int
		want               int
	}{
		{"growth unknown uses configured fallback", 350_000, 50_000, 0, 12, 12},
		{"growth unknown clamps low", 350_000, 50_000, 0, 0, 1},
		{"growth unknown clamps high", 350_000, 50_000, 0, 500, 100},
		{"room over growth", 250_000, 200_000, 10_000, 10, 5},
		{"caps at 100", 350_000, 100_000, 1_000, 10, 100},
		{"over cap is zero", 100_000, 120_000, 1_000, 10, 0},
	}

	for _, tt := range tests {
		if got := dynamicHorizon(tt.cap, tt.context, tt.grow, tt.fallback); got != tt.want {
			t.Errorf("%s: got %d want %d", tt.name, got, tt.want)
		}
	}

	cfg := Defaults()
	cfg.Gate.Horizon = 7
	host := CompactionSettings{Enabled: true, ReserveTokens: 16_384}

	if got := horizonFor(cfg, 1000, 0, 266_384, host); got != 7 {
		t.Errorf("growth unknown horizon = %d", got)
	}

	cfg.ContextCap.Enabled = false
	if got := horizonFor(cfg, 200_000, 10_000, 266_384, host); got != 7 {
		t.Errorf("cap off horizon = %d", got)
	}

	cfg.ContextCap.Enabled = true
	if got := horizonFor(cfg, 200_000, 10_000, 266_384, host); got != 5 {
		t.Errorf("derived cap horizon = %d want 5", got)
	}

	if got := horizonFor(cfg, 90_000, 5_000, 116_384, host); got != 2 {
		t.Errorf("smaller derived cap horizon = %d want 2", got)
	}

	if got := horizonFor(cfg, 200_000, 10_000, 500_000, CompactionSettings{}); got != 7 {
		t.Errorf("failed settings read falls back = %d want 7", got)
	}

	cfg.ContextCap.MaxTokens = 50_000
	if got := horizonFor(cfg, 10_000, 10_000, 500_000, CompactionSettings{}); got != 4 {
		t.Errorf("explicit cap horizon = %d want 4", got)
	}
}

func TestGateFreeMoments(t *testing.T) {
	p := resolve(Model{Provider: "anthropic", ID: "claude-opus-5-5"}, 0)

	tests := []struct {
		name string
		m    moment
		want bool
	}{
		{"warm small prune waits", moment{Since: time.Minute}, false},
		{"cold cache applies", moment{Since: 10 * time.Minute}, true},
		{"invalidated applies", moment{Since: time.Minute, Invalidated: true}, true},
		{"forced applies", moment{Forced: true}, true},
		{"nothing to prune waits", moment{Forced: true}, false},
	}

	for i, tt := range tests {
		removed := 100
		if i == len(tests)-1 {
			removed = 0
		}

		if got := decide(p, tt.m, removed, 100_000, gateOpts()).Apply; got != tt.want {
			t.Errorf("%s: apply = %v", tt.name, got)
		}
	}
}

//nolint:cyclop // checks warm wait, apply, numbers and warmPrunes off
func TestGateWarmMathAndNumbers(t *testing.T) {
	// Sonnet 4.6 on the API: read 0.1, write 1.25. 10 x R x 0.1 >= 2 x T x 1.15 needs R >= 2.3 T.
	p := resolve(Model{Provider: "anthropic", ID: "claude-sonnet-4-6"}, 0)
	warm := moment{Since: time.Minute}

	if v := decide(p, warm, 2000, 1000, gateOpts()); v.Apply || v.Warm {
		t.Errorf("R = 2T must wait: %+v", v)
	}

	v := decide(p, warm, 2400, 1000, gateOpts())
	if !v.Apply || !v.Warm {
		t.Fatalf("R = 2.4T must apply, paying a rebuild: %+v", v)
	}

	if v.Horizon != 10 || v.Removed != 2400 || v.Tail != 1000 || v.Margin != 2 ||
		!near(v.Saving, 2400) || !near(v.Rebuild, 2300) || v.Paid != 1150 {
		t.Errorf("verdict numbers = %+v", v)
	}

	off := gateOpts()
	off.WarmPrunes = false

	if decide(p, warm, 1_000_000, 1, off).Apply {
		t.Error("warmPrunes off must wait")
	}
}

func TestGateUnknownWaits(t *testing.T) {
	p := resolve(Model{Provider: "mystery", ID: "m"}, 0)

	if decide(p, moment{Since: time.Minute}, 1_000_000, 1, gateOpts()).Apply {
		t.Error("unknown pricing must wait while warm")
	}

	if decide(p, moment{Since: 30 * time.Minute}, 1, 1, gateOpts()).Apply {
		t.Error("an unknown TTL is taken as 1h: 30 minutes idle is not cold")
	}
}

func TestGatePaidSubscriptionNumbers(t *testing.T) {
	p := resolve(Model{Provider: "claude", ID: "claude-opus-5-5"}, 0)
	if !near(p.Read, 0.025) || !near(p.Write, 1.25) {
		t.Fatalf("subscription profile = %+v", p)
	}

	v := decide(p, moment{Since: time.Minute}, 1000, 1000, gateOptions{Horizon: 10, Margin: 2, WarmPrunes: true})
	if !near(v.Saving, 250) || !near(v.Rebuild, 2*1000*(1.25-0.025)) {
		t.Fatalf("subscription verdict = %+v", v)
	}
}

func TestMomentFreeFor(t *testing.T) {
	p := profile{TTL: 5 * time.Minute}

	if (moment{Since: 5 * time.Minute}).freeFor(p) {
		t.Error("5 minutes inside 5m TTL plus slack must not be free")
	}

	if !(moment{Since: 6 * time.Minute}).freeFor(p) {
		t.Error("past TTL plus slack must be free")
	}

	if !(moment{Forced: true}).freeFor(p) || !(moment{Invalidated: true}).freeFor(p) {
		t.Error("forced and invalidated are free")
	}
}
