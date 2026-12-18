package dialog

import (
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
	rowThree   = "Three"
	paneBody   = "body"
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
	top := ansi.Strip(titleRowOf(lines))

	if !strings.Contains(top, "Commands") || !strings.Contains(top, "12%") {
		t.Fatalf("title row = %q", top)
	}

	if !style.PiTouch && !strings.Contains(top, style.Diagonal) {
		t.Fatalf("title row lacks the diagonal fill: %q", top)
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

	got := ansi.Strip(lines[0])
	if !strings.HasPrefix(strings.TrimLeft(got, " "), style.ListCursor) || !strings.Contains(got, rowOne) {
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
	line, spans := TabStrip(palette, []string{rowOne, rowTwo, rowThree}, 1, map[int]bool{0: true}, true, 80, "")
	plain := ansi.Strip(line)

	if !strings.Contains(plain, "✓ One") || !strings.Contains(plain, "Two") || len(spans) != 3 {
		t.Fatalf("tabs = %q spans=%v", plain, spans)
	}

	if !strings.Contains(line, "38;2;167;152;215") || !strings.Contains(line, "\x1b[4m") {
		t.Fatalf("active tab lacks Accent+underline: %q", line)
	}

	narrow, _ := TabStrip(palette, []string{rowOne, rowTwo, rowThree, "Four"}, 2, nil, false, 14, "")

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
			{ID: "1", Label: allowSession},
			{ID: "2", Label: "Deny"},
			{ID: "3", Label: "Deny with a reason"},
		},
		Selected: "0",
	}
	block := (&Modal{}).Selector(palette, "permission", sel, Area{X: 0, W: 100, Rows: 40})
	plain := ansi.Strip(strings.Join(block.Lines, "\n"))

	wants, chosen := []string{
		"Permission Required", "Tool     todo", "Subject  (no arguments)", "Rule     todo",
		"▸ Allow", allowSession, "enter answer", "esc deny",
	}, "▸ Allow"
	if style.PiTouch { // Claude Code's prompt: the question, then numbered choices
		wants = []string{"Do you want to proceed?", style.ListCursor + " 1. Yes", "4. No, and tell the agent", "esc no"}
		chosen = style.ListCursor + " 1. Yes"
	}

	for _, want := range wants {
		if !strings.Contains(plain, want) {
			t.Fatalf("permission dialog lacks %q:\n%s", want, plain)
		}
	}

	selected := ""

	for _, line := range block.Lines {
		if strings.Contains(ansi.Strip(line), chosen) {
			selected = line
		}
	}

	if !strings.Contains(selected, "48;2;59;55;80") {
		t.Fatalf("selected permission row lacks SelBg band: %q", selected)
	}
}

// titleRowOf is the row that holds a frame's title: the top border in Pi's look, the row under it otherwise.
func titleRowOf(lines []string) string {
	if style.PiTouch {
		return lines[0]
	}

	return lines[1]
}

// TestTitleMetaKeepsAGap checks that the meta never runs into the fill before it, as "╱╱╱42%" did.
func TestTitleMetaKeepsAGap(t *testing.T) {
	lines := Render(style.Palette{}, MaxWidth, Frame{Title: "Keybinds", Meta: "42%", Parts: []string{paneBody}})
	top := ansi.Strip(titleRowOf(lines))

	fill := style.Diagonal
	if style.PiTouch {
		fill = style.FrameHorizontal
	}

	if strings.Contains(top, fill+"42%") || !strings.Contains(top, fill+" 42%") {
		t.Fatalf("title row = %q", top)
	}

	if w := ansi.StringWidth(titleRowOf(lines)); w != MaxWidth {
		t.Fatalf("title row is %d cells, want %d", w, MaxWidth)
	}
}

// TestHelpRowHasBlankRowAbove checks that the help row is set off from the body by one blank row, and only one.
func TestHelpRowHasBlankRowAbove(t *testing.T) {
	for _, parts := range [][]string{{paneBody}, {paneBody, ""}} {
		lines := Render(style.Palette{}, 40, Frame{Title: "To-Do", Parts: parts, Help: "esc close"})
		help, above := len(lines)-2, len(lines)-3

		if !strings.Contains(ansi.Strip(lines[help]), "esc close") {
			t.Fatalf("help row = %q", ansi.Strip(lines[help]))
		}

		if inner := strings.Trim(ansi.Strip(lines[above]), "│ "); inner != "" {
			t.Fatalf("row above help = %q, want blank", ansi.Strip(lines[above]))
		}

		if inner := strings.Trim(ansi.Strip(lines[above-1]), "│ "); inner != paneBody {
			t.Fatalf("two blank rows above help: %q", ansi.Strip(lines[above-1]))
		}
	}
}

// TestRowsKeepTitlesInLine checks that the focus and the current dot never move a title sideways: every title of a
// list starts in one column, and plain lists start it where the filter's text starts.
func TestRowsKeepTitlesInLine(t *testing.T) {
	column := func(line, title string) int {
		plain := ansi.Strip(line)

		before, _, _ := strings.Cut(plain, title)

		return ansi.StringWidth(before)
	}

	plain := List(style.Palette{}, []Row{{Title: rowOne}, {Title: rowTwo}}, 0, 0, 2, 40)
	if a, b := column(plain[0], rowOne), column(plain[1], rowTwo); a != RowGutter || b != RowGutter {
		t.Fatalf("plain titles at %d and %d, want %d", a, b, RowGutter)
	}

	marked := List(style.Palette{}, []Row{{Title: rowOne}, {Title: rowTwo, Current: true}, {Title: rowThree}}, 1, 0, 3, 40)
	want := column(marked[0], rowOne)

	for i, title := range []string{rowOne, rowTwo, rowThree} {
		if got := column(marked[i], title); got != want {
			t.Fatalf("row %d title at %d, want %d: %q", i, got, want, ansi.Strip(marked[i]))
		}
	}

	for i, line := range marked {
		if w := ansi.StringWidth(line); w != 40 {
			t.Fatalf("row %d is %d cells, want 40", i, w)
		}
	}
}

// TestValueLinesSpaceTheLeader checks that the dots keep a blank cell on both sides and the line fills the width.
func TestValueLinesSpaceTheLeader(t *testing.T) {
	lines := ValueLines(style.Palette{}, "Status", "on", 20, style.FgBase)
	got := ansi.Strip(lines[0])

	if !strings.HasPrefix(got, "Status "+style.DetailSeparator) || !strings.HasSuffix(got, style.DetailSeparator+" on") {
		t.Fatalf("value line = %q", got)
	}

	if w := ansi.StringWidth(got); w != 20 {
		t.Fatalf("value line is %d cells, want 20", w)
	}
}

// TestDockedSpansTheEditor checks that a docked overlay is framed at the editor's width, not the dialog's MaxWidth.
func TestDockedSpansTheEditor(t *testing.T) {
	block := Docked(style.Palette{}, fe.Overlay{Lines: []string{"Questions"}}, 110)

	if w := ansi.StringWidth(block.Lines[0]); w != 110 {
		t.Fatalf("docked frame is %d cells, want 110", w)
	}
}
