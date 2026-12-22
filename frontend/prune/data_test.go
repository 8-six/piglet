package prune

import (
	"strings"
	"testing"
	"time"
)

func fixture() Data {
	return Data{
		Enabled: true, Requests: 12,
		Profile: Profile{
			Name: "anthropic (Claude, 5m)", Read: 0.1, Write: 1.25, TTLSeconds: 300, TTLObserved: true, Known: true,
		},
		Cache: Cache{State: "warm", LastResponseAt: time.Now().Add(-90 * time.Second).UnixMilli()},
		Applied: Applied{
			Results: map[string]int{"duplicate": 4, "hand": 1}, LastRequest: 2100, Tokens: 18400,
			ByKind: map[string]int{"duplicate": 12000, "failed": 6400, "hand": 300}, RebuildCost: 250, NetSavings: 18150,
		},
		Pending: Pending{Results: 3, Tokens: 900},
		Decision: Decision{
			Apply: false, Warm: true, Reason: "waiting for the cache to cool", Horizon: 10, Removed: 900, Tail: 20000,
			Margin: 2, Saving: 180, Rebuild: 460, RebuildCost: 230,
		},
		Cap:      Cap{Enabled: true, Active: true, MaxTokens: 350_000, Used: 210_000, Percent: 60},
		Compress: Compress{Enabled: true, Results: 2, Queued: 2, QueuedTokens: 400},
		Nudge:    Nudge{Count: 1, LastTokens: 150_000, LastAt: 1},
		Settings: SettingsStatus{Errors: []string{`prune.json: unknown key "bad"`}, UnknownKeys: []string{"bad"}},
	}
}

func TestData_StatusAndCacheLine(t *testing.T) {
	now := time.Now()
	d := fixture()

	if d.Status() != "on" || !d.Shown() || d.Saved("duplicate") != 12000 {
		t.Error("status or saved")
	}

	if line := d.CacheLine(now); !strings.Contains(line, "warm") || !strings.Contains(line, "left") {
		t.Errorf("warm = %q", line)
	}

	if line := d.CacheLine(now.Add(time.Hour)); !strings.HasPrefix(line, "cold") {
		t.Errorf("expired = %q", line)
	}

	d.Profile.TTLSeconds = 0

	if line := d.CacheLine(now); !strings.HasSuffix(line, "old") {
		t.Errorf("no TTL = %q", line)
	}

	if got := (Data{}).CacheLine(now); got != "unknown" || (Data{}).Status() != "off" || (Data{}).Shown() {
		t.Errorf("empty = %q", got)
	}

	if got := (Data{Paused: true}).Status(); !strings.HasPrefix(got, "paused") {
		t.Errorf("paused = %q", got)
	}
}

func TestKinds_NameTheHandPruned(t *testing.T) {
	for _, kind := range Kinds {
		if kind.ID == "hand" && kind.Label != "" {
			return
		}
	}

	t.Fatalf("hand kind missing from %+v", Kinds)
}
