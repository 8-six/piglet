package editor

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestViewPadsWithPromptRows(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []string
	}{
		{name: "empty", text: "", want: []string{"  > Ready!", "::: ", "::: "}},
		{name: "one line", text: "hi", want: []string{"  > hi", "::: ", "::: "}},
		{name: "two lines", text: "a\nb", want: []string{"  > a", "::: b", "::: "}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows := View(style.Palette{}, fe.Editor{Text: tt.text, Cursor: len(tt.text)}, 40, 0, Ready)

			if len(rows) != MinTextRows+1 {
				t.Fatalf("rows = %d, want %d", len(rows), MinTextRows+1)
			}

			for i, want := range tt.want {
				got := strings.TrimRight(ansi.Strip(rows[i]), " ")
				if !strings.HasPrefix(got, strings.TrimRight(want, " ")) {
					t.Errorf("row %d = %q, want prefix %q", i, got, want)
				}
			}
		})
	}
}

func TestViewChipRowOnlyWithChips(t *testing.T) {
	text := "see [paste #1 +9 lines]"
	rows := View(style.Palette{}, fe.Editor{Text: text, Cursor: len(text)}, 40, 0, Ready)

	if len(rows) != MinTextRows+2 || !strings.Contains(ansi.Strip(rows[0]), "paste #1") {
		t.Errorf("rows = %q, want a chip row then %d text rows", rows, MinTextRows)
	}
}

func TestViewEndsWithBlankRow(t *testing.T) {
	rows := View(style.Palette{}, fe.Editor{}, 40, 0, Ready)

	if last := ansi.Strip(rows[len(rows)-1]); last != "" {
		t.Errorf("last row = %q, want the blank margin row", last)
	}
}

func TestPlaceholderPicksByState(t *testing.T) {
	tests := []struct {
		state State
		pick  int
		want  string
	}{
		{Ready, 0, "Ready!"},
		{Ready, 3, "Ready for instructions"},
		{Ready, 4, "Ready!"},
		{Drafting, 1, "Ready..."},
		{Working, 0, "Working!"},
		{Working, 5, "Thinking..."},
		{Working, 6, "Working!"},
	}

	for _, tt := range tests {
		if got := Placeholder(tt.state, tt.pick); got != tt.want {
			t.Errorf("Placeholder(%d, %d) = %q, want %q", tt.state, tt.pick, got, tt.want)
		}
	}
}

func TestViewShowsTheEditorsOwnPlaceholder(t *testing.T) {
	rows := View(style.Palette{}, fe.Editor{Placeholder: "Type here"}, 40, 0, Ready)

	if got := strings.TrimRight(ansi.Strip(rows[0]), " "); got != "  > Type here" {
		t.Errorf("first row = %q", got)
	}
}

func TestViewShowsTheStartingPlaceholderUntilPiGTakesInput(t *testing.T) {
	rows := ViewWith(style.Palette{}, fe.Editor{}, 40, 0, Ready, Options{Starting: true, Hover: -1})

	if got := strings.TrimSpace(ansi.Strip(rows[0])); !strings.HasPrefix(got, "> Starting...") {
		t.Errorf("first row = %q, want the starting placeholder", got)
	}

	rows = ViewWith(style.Palette{}, fe.Editor{}, 40, 0, Ready, Options{Hover: -1})
	if got := strings.TrimSpace(ansi.Strip(rows[0])); !strings.HasPrefix(got, "> Ready!") {
		t.Errorf("first row = %q, want the ready placeholder after input is taken", got)
	}
}

func TestViewSelectedPaintsTheRangeAsSelected(t *testing.T) {
	palette := style.Palette{style.Primary: "#010203", style.OnPrimary: "#040506"}
	rows := ViewSelected(palette, fe.Editor{Text: "hello", Cursor: 5}, 40, 0, Ready, 1, 3)

	if want := palette.Fill(style.Primary, style.OnPrimary, "el"); !strings.Contains(rows[0], "h"+want+"lo") {
		t.Errorf("row = %q, want %q selected", rows[0], "el")
	}

	if strings.Contains(rows[0], "\x1b[7m") {
		t.Errorf("the cursor is drawn over a selection: %q", rows[0])
	}
}

func TestViewDrawsTheCursorWithoutASelection(t *testing.T) {
	rows := View(style.Palette{}, fe.Editor{Text: "ab", Cursor: 1}, 40, 0, Ready)

	if !strings.Contains(rows[0], "a\x1b[7mb\x1b[27m") {
		t.Errorf("row = %q, want the cursor on b", rows[0])
	}
}

func TestViewWithDrawsImageBlocksAsLabels(t *testing.T) {
	text := "x " + imgPath
	blocks := Options{Blocks: true, Hover: -1}
	rows := ViewWith(style.Palette{}, fe.Editor{Text: text, Cursor: len(text)}, 60, 0, Ready, blocks)

	if got := strings.TrimRight(ansi.Strip(rows[0]), " "); got != "  > x  ▣ image #1" {
		t.Errorf("row = %q, want the path replaced by the block label", got)
	}

	plain := ViewWith(style.Palette{}, fe.Editor{Text: text, Cursor: len(text)}, 200, 0, Ready, Options{Hover: -1})
	if !strings.Contains(ansi.Strip(plain[0]), imgPath) {
		t.Errorf("blocks off must keep the path: %q", plain[0])
	}
}

func TestPaintBlockShiftsColourWhenHoveredOrSelected(t *testing.T) {
	palette := style.Palette{
		style.FgBase: "#ffffff", style.FgMoreSubtle: "#111111", style.FgSubtle: "#222222",
		style.Primary: "#333333", style.OnPrimary: "#444444",
	}
	atom := Atom{Text: " ▣ image #1 ", Start: 2, Block: &Block{To: 20}}

	resting := paintBlock(palette, atom, Options{Hover: -1})
	hovered := paintBlock(palette, atom, Options{Hover: 2})
	selected := paintBlock(palette, atom, Options{From: 0, To: 30, Hover: -1})

	if resting == hovered || resting == selected || hovered == selected {
		t.Errorf("resting, hovered and selected blocks look alike: %q %q %q", resting, hovered, selected)
	}

	if want := palette.Fill(style.Primary, style.OnPrimary, atom.Text); selected != want {
		t.Errorf("selected = %q, want %q", selected, want)
	}
}

func TestPaintSpanSelectsByUTF16Offset(t *testing.T) {
	palette := style.Palette{style.Primary: "#010203", style.OnPrimary: "#040506"}

	// The emoji is two UTF-16 units: [2, 3) is the first of them, so the second rune starts past the range.
	got := paintSpan(palette, "a😀b", 0, 1, 3)

	if want := "a" + palette.Fill(style.Primary, style.OnPrimary, "😀") + "b"; got != want {
		t.Errorf("paintSpan = %q, want %q", got, want)
	}
}

func TestWithCursorInvertsTheCellOrAppendsOne(t *testing.T) {
	tests := []struct {
		name string
		text string
		col  int
		want string
	}{
		{"inside", "abc", 1, "a\x1b[7mb\x1b[27mc"},
		{"at the end", "ab", 2, "ab\x1b[7m \x1b[27m"},
		{"empty", "", 0, "\x1b[7m \x1b[27m"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := withCursor(tt.text, tt.col); got != tt.want {
				t.Errorf("withCursor = %q, want %q", got, tt.want)
			}
		})
	}
}
