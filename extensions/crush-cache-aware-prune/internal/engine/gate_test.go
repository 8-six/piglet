package engine

import (
	"testing"
	"time"
)

func gateOpts() gateOptions { return gateOptions{Horizon: 10, Margin: 2, WarmPrunes: true} }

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
	}

	for _, tt := range tests {
		if got := decide(p, tt.m, 100, 100_000, gateOpts()).Apply; got != tt.want {
			t.Errorf("%s: apply = %v", tt.name, got)
		}
	}

	if decide(p, moment{Forced: true}, 0, 0, gateOpts()).Apply {
		t.Error("nothing to prune must not apply")
	}
}

func TestGateWarmMath(t *testing.T) {
	// Sonnet 4.6 on the API: read 0.1, write 1.25. 10 x R x 0.1 >= 2 x T x 1.15 needs R >= 2.3 T.
	p := resolve(Model{Provider: "anthropic", ID: "claude-sonnet-4-6"}, 0)
	warm := moment{Since: time.Minute}

	if decide(p, warm, 2000, 1000, gateOpts()).Apply {
		t.Error("R = 2T must wait")
	}

	if v := decide(p, warm, 2400, 1000, gateOpts()); !v.Apply || !v.Warm {
		t.Error("R = 2.4T must apply, paying a rebuild")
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
