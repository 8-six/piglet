package prune

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func sample(now time.Time) Data {
	return Data{
		Enabled: true, Requests: 12,
		Profile: Profile{TTLSeconds: 300},
		Cache:   Cache{State: "warm", LastResponseAt: now.Add(-90 * time.Second).UnixMilli()},
		Applied: Applied{
			Tokens: 18_400, LastRequest: 2_400,
			ByKind: map[string]int{"duplicate": 12_000, "failed": 6_400},
		},
		Pending:  Pending{Results: 3, Tokens: 900},
		Decision: Decision{Reason: "waiting for the cache to cool"},
		Cap:      Cap{Enabled: true, Active: true, MaxTokens: 350_000, Used: 210_000, Percent: 60},
	}
}

func TestLinesListTheSection(t *testing.T) {
	now := time.Unix(2_000_000, 0)
	out := ansi.Strip(strings.Join(Lines(style.Palette{}, sample(now), now, 80), "\n"))

	for _, want := range []string{
		"Pruning", "on", "18.4k tokens over 12 requests", "Repeated calls", "12k tokens", "Failed calls", "6.4k tokens",
		"3 results, 900 tokens", "warm · 1m 30s old · 3m 30s left", "waiting for the cache to cool", "210k/350k", "60%",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("section lacks %q\n%s", want, out)
		}
	}

	if strings.Contains(out, "Superseded reads") {
		t.Error("a kind that saved nothing is listed")
	}
}

func TestLinesAreEmptyWithoutAReport(t *testing.T) {
	if got := Lines(style.Palette{}, Data{}, time.Now(), 80); len(got) != 0 {
		t.Errorf("an empty report drew %d lines", len(got))
	}
}

func TestLinesFillTheWidth(t *testing.T) {
	now := time.Unix(2_000_000, 0)

	for i, line := range Lines(style.Palette{}, sample(now), now, 60) {
		if got := ansi.StringWidth(line); got > 60 {
			t.Errorf("line %d is %d cells wide, over 60: %q", i, got, ansi.Strip(line))
		}
	}
}

func TestCapBarNeedsRoom(t *testing.T) {
	now := time.Unix(2_000_000, 0)
	wide := Lines(style.Palette{}, sample(now), now, 80)
	narrow := Lines(style.Palette{}, sample(now), now, 18)

	if len(wide) != len(narrow)+1 {
		t.Errorf("wide section has %d lines and narrow %d, want the bar only when it fits", len(wide), len(narrow))
	}
}

func TestStatus(t *testing.T) {
	tests := []struct {
		data Data
		want string
	}{
		{Data{Enabled: true}, "on"},
		{Data{}, "off"},
		{Data{Enabled: true, Paused: true}, "paused (/prune on to resume)"},
	}

	for _, tt := range tests {
		if got := tt.data.Status(); got != tt.want {
			t.Errorf("Status(%+v) = %q, want %q", tt.data, got, tt.want)
		}
	}
}
