package prune

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/style"
)

func TestLines_ShowsNewPruningFigures(t *testing.T) {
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

func TestLines_DefaultProfileAndNoNoise(t *testing.T) {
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
