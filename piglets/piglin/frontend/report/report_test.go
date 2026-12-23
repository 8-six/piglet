package report

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/style"
)

func testPalette() style.Palette {
	return style.Palette{
		style.Text: "#e2e0e8", style.TextMuted: "#b9b7c4", style.TextSubtle: "#9693a3",
		style.Accent: "#b9a8f5", style.Separator: "#56546a", style.Secondary: "#8b87a1",
	}
}

func TestReport_CostTotalDashWithoutPrice(t *testing.T) {
	rows := costLines(testPalette(), &Cost{Input: 4800, Output: 325, Messages: 12}, 70)

	plain := ansi.Strip(strings.Join(rows, "\n"))
	if !strings.Contains(plain, "Total") || !strings.Contains(plain, "—") {
		t.Fatalf("cost rows = %q", plain)
	}

	for _, row := range rows {
		if strings.HasPrefix(ansi.Strip(row), "Total") && strings.Contains(ansi.Strip(row), "by plan") {
			t.Fatalf("Total still says by plan: %q", ansi.Strip(row))
		}
	}

	note := rows[len(rows)-1]
	if !strings.Contains(note, "\x1b[38;2;185;183;196m") {
		t.Fatalf("note is not muted: %q", note)
	}
}

func TestReport_TitleShowsScrollPercent(t *testing.T) {
	lines := make([]string, 80)
	for i := range lines {
		lines[i] = "line"
	}

	v := View{Title: TitlePrompts, Prompt: strings.Join(lines, "\n")}
	block := v.Render(testPalette(), dialogArea(76, 24))

	title := ansi.Strip(block.Lines[0] + block.Lines[1]) // the top border holds the title in Pi's look
	if !strings.Contains(title, "%") {
		t.Fatalf("title lacks scroll percent: %q", title)
	}
}

func dialogArea(w, rows int) dialog.Area { return dialog.Area{X: 0, W: w, Rows: rows} }

func TestReport_CostShowsRecordedUsage(t *testing.T) {
	c := &Cost{Input: 1000, Messages: 1, Extra: []Extra{{Kind: "subagent", Calls: 2, Tokens: 1500, Cost: 0.25}}}
	plain := ansi.Strip(strings.Join(costLines(testPalette(), c, 70), "\n"))

	for _, want := range []string{"Subagents", "2 calls · 1.5k tokens = $0.25", "$0.25", "billed by plan"} {
		if !strings.Contains(plain, want) {
			t.Errorf("cost rows lack %q:\n%s", want, plain)
		}
	}

	if strings.Contains(plain, "/M") {
		t.Errorf("an unpriced model shows per-token prices:\n%s", plain)
	}
}

func TestReport_CostDropsTheRatesWhenNarrow(t *testing.T) {
	c := &Cost{Input: 18_000, CacheRead: 18_000, InputRate: 3, CacheReadRate: 0.3, Messages: 1}

	for width, want := range map[int]string{50: "18k × $3.00/M = $0.05", 28: "18k = $0.05"} {
		rows := costLines(testPalette(), c, width)
		if got := ansi.Strip(strings.Join(rows, "\n")); !strings.Contains(got, want) {
			t.Errorf("width %d lacks %q:\n%s", width, want, got)
		}

		for _, row := range rows {
			if ansi.StringWidth(row) > width {
				t.Errorf("width %d: %q is too wide", width, row)
			}
		}
	}
}
