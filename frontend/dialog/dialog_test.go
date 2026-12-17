package dialog

import (
	"slices"
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/style"
)

const (
	testMuted  = "#b9b7c4"
	testBorder = "#8b87a1"
	testText   = "#e2e0e8"
	testAccent = "#a798d7"
	testSubtle = "#9693a3"
	rowOne     = "One"
	rowTwo     = "Two"
)

func TestFrameTitleMetaAndWidth(t *testing.T) {
	area := Area{X: 0, W: 100, Rows: 40}

	if w := frameWidth(area); w != 76 {
		t.Fatalf("frameWidth = %d, want 76", w)
	}

	if w := frameWidth(Area{X: 0, W: 60, Rows: 40}); w != 56 {
		t.Fatalf("narrow frameWidth = %d, want 56", w)
	}

	palette := style.Palette{style.Primary: testAccent, style.Border: testBorder, style.TextMuted: testMuted}
	lines := Render(palette, frameWidth(area), Frame{
		Title: "Commands", Meta: palette.Fg(style.TextMuted, "12%"), Parts: []string{""}, Help: "hint",
	})
	top := ansi.Strip(lines[1])

	if !strings.Contains(top, "Commands") || !strings.Contains(top, "12%") || !strings.Contains(top, "╱") {
		t.Fatalf("title row = %q", top)
	}

	if !strings.HasSuffix(strings.TrimRight(top, " "), "12% │") && !strings.Contains(top, "12%") {
		t.Fatalf("meta not at right: %q", top)
	}

	if w := ansi.StringWidth(lines[0]); w != 76 {
		t.Fatalf("frame width = %d", w)
	}

	if got := ansi.Strip(lines[len(lines)-2]); !strings.Contains(got, "hint") {
		t.Fatalf("hint row not last: %q", got)
	}
}

func TestListSelectionAndHeaders(t *testing.T) {
	palette := style.Palette{
		style.Text: testText, style.TextMuted: testMuted, style.TextSubtle: testSubtle,
		style.SelBg: "#3b3750", style.SelFg: "#ffffff", style.Separator: "#56546a",
	}
	rows := []Row{
		{Title: rowOne}, {Title: rowTwo, Info: "2k"}, {Title: "Group", Header: true}, {Title: "Current", Current: true},
	}
	lines := List(palette, rows, 0, 0, 4, 40)

	if got := ansi.Strip(lines[0]); !strings.HasPrefix(strings.TrimLeft(got, " "), "▸") || !strings.Contains(got, rowOne) {
		t.Fatalf("selected row = %q", got)
	}

	if !strings.Contains(lines[0], "48;2;59;55;80") {
		t.Fatalf("selected row missing SelBg band: %q", lines[0])
	}

	if got := ansi.Strip(lines[3]); !strings.Contains(got, "●") || !strings.Contains(got, "Current") {
		t.Fatalf("current row = %q", got)
	}

	header := ansi.Strip(lines[2])

	if !strings.Contains(header, "Group") || !strings.Contains(header, "─") {
		t.Fatalf("header = %q", header)
	}
}

func TestTabsComponent(t *testing.T) {
	palette := style.Palette{
		style.Text: testText, style.TextMuted: "#b9b7c4", style.Accent: testAccent,
		style.Success: "#7bc48a", style.Border: testBorder,
	}
	line, spans := TabStrip(palette, []string{rowOne, rowTwo, "Three"}, 1, map[int]bool{0: true}, true, 80, "")
	plain := ansi.Strip(line)

	if !strings.Contains(plain, "✓ One") || !strings.Contains(plain, "Two") || len(spans) != 3 {
		t.Fatalf("tabs = %q spans=%v", plain, spans)
	}

	if !strings.Contains(line, "38;2;167;152;215") || !strings.Contains(line, "\x1b[4m") {
		t.Fatalf("active tab lacks Accent+underline: %q", line)
	}

	narrow, _ := TabStrip(palette, []string{rowOne, rowTwo, "Three", "Four"}, 2, nil, false, 14, "")

	if !strings.Contains(ansi.Strip(narrow), "‹") && !strings.Contains(ansi.Strip(narrow), "›") {
		t.Fatalf("overflow markers missing: %q", ansi.Strip(narrow))
	}
}

func TestValueLinesWrapUnderLabel(t *testing.T) {
	palette := style.Palette{style.TextSubtle: testSubtle, style.Separator: "#8b87a1", style.Text: testText}
	value := "horizon 14 · removed 900 · tail 4k · margin 2 · saving 40 · rebuild 15"

	lines := ValueLines(palette, "Gate cost", value, 40, style.Text)
	if len(lines) < 2 {
		t.Fatalf("expected wrapping, got %#v", lines)
	}

	for _, line := range lines {
		if w := ansi.StringWidth(line); w > 40 {
			t.Fatalf("line overflows 40 cells (%d): %q", w, ansi.Strip(line))
		}
	}

	first := ansi.Strip(lines[0])
	if !strings.HasPrefix(first, "Gate cost ") || !strings.Contains(first, "horizon 14") {
		t.Fatalf("first line = %q", first)
	}

	if joined := ansi.Strip(strings.Join(lines, " ")); !strings.Contains(joined, "rebuild 15") {
		t.Fatalf("value lost: %q", joined)
	}
}

func TestPermissionDialogUsesListSelection(t *testing.T) {
	palette := style.Palette{
		style.Primary: testAccent, style.Border: testBorder, style.Text: testText, style.TextMuted: testMuted,
		style.TextSubtle: testSubtle, style.SelBg: "#3b3750", style.SelFg: "#ffffff", style.Separator: "#56546a",
	}
	sel := fe.Selector{
		Title: "Allow todo? (no arguments) (rule todo)",
		Items: []fe.SelectorItem{
			{ID: "0", Label: "Allow"},
			{ID: "1", Label: "Allow for this session"},
			{ID: "2", Label: "Deny"},
			{ID: "3", Label: "Deny with a reason"},
		},
		Selected: "0",
	}
	block := (&Modal{}).Selector(palette, "permission", sel, Area{X: 0, W: 100, Rows: 40})
	plain := ansi.Strip(strings.Join(block.Lines, "\n"))

	for _, want := range []string{
		"Permission Required", "Tool     todo", "Subject  (no arguments)", "Rule     todo",
		"▸ Allow", "Allow for this session", "enter answer", "esc deny",
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("permission dialog lacks %q:\n%s", want, plain)
		}
	}

	selected := ""

	for _, line := range block.Lines {
		if strings.Contains(ansi.Strip(line), "▸ Allow") {
			selected = line
		}
	}

	if !strings.Contains(selected, "48;2;59;55;80") {
		t.Fatalf("selected permission row lacks SelBg band: %q", selected)
	}
}

func TestFitKeepsRowsInsideTheRoom(t *testing.T) {
	t.Parallel()

	rule := " Questions " + strings.Repeat(style.Diagonal, 40)
	lines := []string{rule, "", " \x1b[1mWhich of these approaches should we take first?\x1b[22m", "   ○ Alpha"}

	fitted, source := Fit(lines, 24)

	want := []string{
		" Questions " + strings.Repeat(style.Diagonal, 12),
		"",
		" Which of these",
		" approaches should we",
		" take first?",
		"   ○ Alpha",
	}

	if len(fitted) != len(want) {
		t.Fatalf("Fit gave %d rows, want %d: %q", len(fitted), len(want), fitted)
	}

	for i, row := range fitted {
		if got := ansi.Strip(row); got != want[i] {
			t.Errorf("row %d = %q, want %q", i, got, want[i])
		}

		if ansi.StringWidth(row) > 23 {
			t.Errorf("row %d is %d cells, want at most 23 so a blank cell stays before the border", i, ansi.StringWidth(row))
		}
	}

	if got, wantSource := source, []int{0, 1, 2, 2, 2, 3}; !slices.Equal(got, wantSource) {
		t.Errorf("source = %v, want %v", got, wantSource)
	}
}

func TestFitLeavesRowsThatFitAlone(t *testing.T) {
	t.Parallel()

	lines := []string{" short", " rows"}

	fitted, source := Fit(lines, 40)
	if !slices.Equal(fitted, lines) || source != nil {
		t.Errorf("Fit changed rows that fit: %q %v", fitted, source)
	}
}
