package sidebar

import (
	"strings"
	"testing"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/layout"
	"github.com/8-six/truffle/frontend/style"
)

func TestHeaderDetailsKeepsRestWithLongPath(t *testing.T) {
	palette := style.Resolve(nil)
	details := HeaderDetails(palette, fe.Footer{
		Cwd:          "/tmp/a-very-long-directory-name/that/keeps/going/and/going/work",
		ContextUsage: fe.ContextUsage{Tokens: 1200, Percent: 1.2, ContextWindow: 128000},
	}, Live{}, 40)
	plain := ansi.Strip(strings.Join(details, " "))

	if !strings.Contains(plain, "…") || !strings.Contains(plain, "1%") {
		t.Fatalf("header details = %q", plain)
	}
}

func TestScrollbarOnlyWhenContentOverflows(t *testing.T) {
	palette := style.Resolve(nil)
	in := Input{Footer: fe.Footer{Cwd: "/tmp/project"}, Now: time.Unix(1_700_000_000, 0)}

	var short Sidebar

	shortLines := ansi.Strip(strings.Join(short.Render(palette, in, 38, 30), "\n"))
	if strings.Contains(shortLines, style.ScrollbarThumb) || strings.Contains(shortLines, style.ScrollbarTrack) {
		t.Fatalf("short sidebar drew a scrollbar:\n%s", shortLines)
	}

	var tall Sidebar

	tallLines := ansi.Strip(strings.Join(tall.Render(palette, in, 38, 8), "\n"))
	if !strings.Contains(tallLines, style.ScrollbarThumb) {
		t.Fatalf("overflowing sidebar has no scrollbar:\n%s", tallLines)
	}
}

func TestGoalRowsStatusAndShortTokens(t *testing.T) {
	palette := style.Palette{
		style.Warning: "#e0b34f", style.Text: "#e2e0e8", style.TextMuted: "#b9b7c4", style.TextSubtle: "#9693a3",
	}
	rows := goalRows(palette, &GoalData{
		Text: "Blocked capture", Status: "paused", StopReason: "blocked",
		Turns: 0, MaxTurns: 20, Tokens: 1000, MaxTokens: 200000,
	}, 38)

	if plain := ansi.Strip(rows[0]); plain != "! Blocked capture" {
		t.Fatalf("goal status row = %q", plain)
	}

	if !strings.Contains(rows[0], "224;179;79m"+style.Status("paused").Glyph) {
		t.Fatalf("goal status icon is not Warning: %q", rows[0])
	}

	plain := ansi.Strip(rows[1])
	if !strings.Contains(plain, "0/20 · 1k/200k") || strings.Contains(plain, "1K") {
		t.Fatalf("goal usage row = %q", plain)
	}
}

func TestLetterformsCoverTheWordmark(t *testing.T) {
	t.Parallel()

	for _, r := range layout.Wordmark {
		rows, ok := letterforms[r]
		if !ok {
			t.Fatalf("no letterform for %q", r)
		}

		for _, row := range rows[1:] {
			if ansi.StringWidth(row) != ansi.StringWidth(rows[0]) {
				t.Fatalf("letterform %q has rows of different widths: %q", r, rows)
			}
		}
	}
}
