//nolint:goconst // test fixtures repeat literal keys and kind names
package prune

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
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

func TestLinesShowsNewPruningFigures(t *testing.T) {
	d := fixture()
	lines := Lines(style.Palette{}, d, time.Now(), 140)
	got := ansi.Strip(strings.Join(lines, "\n"))

	for _, want := range []string{
		"18.4k tokens over 12 requests", "Pruned by hand", "Rebuild", "Net", "Queued", "2 compress results",
		"Price", "anthropic (Claude, 5m)", "read 0.1", "write 1.25", "TTL 5m 0s (observed)",
		"Gate", "waiting for the cache to cool", "Gate cost", "horizon 10", "removed 900", "tail 20k",
		"margin 2", "saving 180", "rebuild 460", "Nudge", "1 so far", "Settings", "unknown key",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("lines missing %q:\n%s", want, got)
		}
	}

	for _, line := range lines {
		if width := ansi.StringWidth(line); width > 140 {
			t.Errorf("line wider than 140: %d %q", width, line)
		}
	}
}

func TestLinesDefaultProfileAndNoNoise(t *testing.T) {
	d := Data{Enabled: true, Profile: Profile{Name: "unknown", TTLSeconds: 300}}
	got := ansi.Strip(strings.Join(Lines(style.Palette{}, d, time.Now(), 120), "\n"))

	if !strings.Contains(got, "TTL 5m 0s (default)") {
		t.Errorf("default profile line:\n%s", got)
	}

	for _, unwanted := range []string{"Rebuild", "Queued", "Gate cost", "Nudge", "Settings"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("unexpected %q in:\n%s", unwanted, got)
		}
	}

	if Lines(style.Palette{}, Data{}, time.Now(), 120) != nil {
		t.Error("empty data should draw nothing")
	}
}

//nolint:cyclop // checks every helper exposed by the package
func TestKindsAndHelpers(t *testing.T) {
	found := false

	for _, kind := range Kinds {
		if kind.ID == "hand" && kind.Label != "" {
			found = true
		}
	}

	if !found {
		t.Fatalf("hand kind missing from %+v", Kinds)
	}

	d := fixture()

	if !strings.Contains(d.Brief(), "Prune saved 2.1k") || !strings.Contains(d.Brief(), "900 pending") {
		t.Errorf("brief = %q", d.Brief())
	}

	if d.Status() != "on" || !d.Shown() || d.Saved("duplicate") != 12000 {
		t.Error("status or saved")
	}

	if line := d.CacheLine(time.Now()); !strings.Contains(line, "warm") || !strings.Contains(line, "left") {
		t.Errorf("cache line = %q", line)
	}

	restore := &Restore{Calls: []Call{{ID: "a", Turn: 1, Tool: "read"}, {ID: "b", Turn: 2, Tool: "bash"}}}
	restore.Open()

	if restore.Target() != "b" {
		t.Fatalf("newest target = %q", restore.Target())
	}

	restore.Click(1)

	if restore.Target() != "a" {
		t.Fatalf("clicked target = %q", restore.Target())
	}
}
