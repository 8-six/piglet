package editor

import (
	"strings"
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestWrapCursor(t *testing.T) {
	tests := []struct {
		name                 string
		text                 string
		cursor, width        int
		rows                 int
		cursorRow, cursorCol int
	}{
		{name: "empty", text: "", rows: 1},
		{name: "newline", text: "ab\ncd", cursor: 4, width: 10, rows: 2, cursorRow: 1, cursorCol: 1},
		{name: "wrap", text: "abcdef", cursor: 5, width: 4, rows: 2, cursorRow: 1, cursorCol: 1},
		{name: "end of full row", text: "abcd", cursor: 4, width: 4, rows: 2, cursorRow: 1},
		{name: "surrogate pair", text: "😀a", cursor: 3, width: 10, rows: 1, cursorCol: 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lay := Wrap(tt.text, tt.cursor, max(tt.width, 1))
			if len(lay.Rows) != tt.rows || lay.CursorRow != tt.cursorRow || lay.CursorCol != tt.cursorCol {
				t.Errorf("rows=%d cursor=(%d,%d), want rows=%d cursor=(%d,%d)", len(lay.Rows), lay.CursorRow,
					lay.CursorCol, tt.rows, tt.cursorRow, tt.cursorCol)
			}
		})
	}
}

func TestHeight(t *testing.T) {
	tests := []struct {
		name string
		text string
		want int
	}{
		{name: "empty keeps the minimum", text: "", want: 4},
		{name: "three lines", text: "a\nb\nc", want: 4},
		{name: "grows", text: "a\nb\nc\nd\ne", want: 6},
		{name: "capped", text: strings.Repeat("x\n", 40), want: 16},
		{name: "chip row only with a chip", text: "[paste #1 +9 lines]", want: 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Height(tt.text, 0, 40); got != tt.want {
				t.Errorf("Height = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestNewlineEdit(t *testing.T) {
	edit := NewlineEdit("a😀b", 3)
	if edit.From != 3 || edit.To != 3 || edit.Cursor != 4 || edit.Len != 4 || edit.Text != "\n" {
		t.Errorf("edit = %+v", edit)
	}
}

func TestIsNewline(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  bool
	}{
		{name: "line feed", input: "\n", want: true},
		{name: "shift+enter csi u", input: "\x1b[13;2u", want: true},
		{name: "shift+enter press", input: "\x1b[13;2:1u", want: true},
		{name: "shift+enter repeat", input: "\x1b[13;2:2u", want: true},
		{name: "shift+enter alternate keys", input: "\x1b[13::13;2:1u", want: true},
		{name: "shift+enter modifyOtherKeys", input: "\x1b[27;2;13~", want: true},
		{name: "ctrl+j csi u", input: "\x1b[106;5u", want: true},
		{name: "ctrl+j press", input: "\x1b[106;5:1u", want: true},
		{name: "shift+enter release", input: "\x1b[13;2:3u", want: false},
		{name: "plain enter", input: "\r", want: false},
		{name: "plain enter csi u", input: "\x1b[13u", want: false},
		{name: "ctrl+enter", input: "\x1b[13;5u", want: false},
		{name: "j", input: "j", want: false},
		{name: "ctrl+k", input: "\x1b[107;5u", want: false},
		{name: "arrow", input: "\x1b[A", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsNewline(tt.input); got != tt.want {
				t.Errorf("IsNewline(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestChips(t *testing.T) {
	got := Chips("see [paste #1 +24 lines] and [paste #2]")
	if len(got) != 2 || got[0] != "paste #1" {
		t.Errorf("Chips = %v", got)
	}

	shown, more := FitChips([]string{"paste #1", "paste #2", "paste #3"}, 28)
	if len(shown) != 1 || more != 2 {
		t.Errorf("FitChips = %v, %d more", shown, more)
	}
}

func TestStatusItemsDropIcons(t *testing.T) {
	items := StatusItems([]string{"\x1b[32mClaude Team · 5h 3% ↻4h · 7d 3% ↻5d\x1b[0m"})
	if len(items) != 3 || items[1].Key != "5h" || items[1].Value != "3% · 4h" {
		t.Errorf("items = %+v", items)
	}
}

func TestHelpRowTruncates(t *testing.T) {
	palette := style.Palette{}
	wide := ansi.Strip(HelpRow(palette, 80, []string{"Claude Team · 5h 3%"}, Ready))

	if !strings.Contains(wide, "ctrl+j newline") || strings.Contains(wide, "↻") {
		t.Errorf("wide row = %q", wide)
	}

	for width := range 80 {
		if got := ansi.StringWidth(HelpRow(palette, width, []string{"Claude Team · 5h 3%"}, Working)); got > width {
			t.Fatalf("width %d: row is %d cells", width, got)
		}
	}
}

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

func TestHelpRowKeepsHintsByRank(t *testing.T) {
	var palette style.Palette

	tests := []struct {
		name  string
		width int
		want  string
	}{
		{"wide", 80, "enter send • ctrl+j newline • ? keys • ctrl+c quit"},
		{"drops quit then newline", 22, "enter send • ? keys"},
		{"only send", 10, "enter send"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ansi.Strip(HelpRow(palette, tt.width, nil, Ready))
			if got != tt.want {
				t.Errorf("HelpRow = %q, want %q", got, tt.want)
			}
		})
	}
}
