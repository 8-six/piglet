package editor

import "testing"

func TestDecode(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  Action
	}{
		{name: "ctrl+backspace kitty", input: "\x1b[127;5u", want: DeleteWordBack},
		{name: "ctrl+backspace with event", input: "\x1b[127;5:2u", want: DeleteWordBack},
		{name: "ctrl+backspace modifyOtherKeys", input: "\x1b[27;5;127~", want: DeleteWordBack},
		{name: "ctrl+backspace release", input: "\x1b[127;5:3u"},
		{name: "plain backspace", input: "\x1b[127u"},
		{name: "ctrl+delete", input: "\x1b[3;5~", want: DeleteWordForward},
		{name: "alt+delete", input: "\x1b[3;3~", want: DeleteWordForward},
		{name: "ctrl+delete with num lock", input: "\x1b[3;133~", want: DeleteWordForward},
		{name: "plain delete", input: "\x1b[3~"},
		{name: "ctrl+home", input: "\x1b[1;5H", want: DocStart},
		{name: "ctrl+home 1~", input: "\x1b[1;5~", want: DocStart},
		{name: "ctrl+end", input: "\x1b[1;5F", want: DocEnd},
		{name: "ctrl+z", input: "\x1b[122;5u", want: Undo},
		{name: "ctrl+shift+z", input: "\x1b[122;6u", want: Redo},
		{name: "ctrl+shift+z uppercase", input: "\x1b[90:122;6u", want: Redo},
		{name: "legacy ctrl+z stays PiG's", input: "\x1a"},
		{name: "legacy ctrl+h stays PiG's", input: "\x08"},
		{name: "alt+left stays PiG's", input: "\x1b[1;3D"},
		{name: "text", input: "x"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Decode(tt.input)
			if got != tt.want || ok != (tt.want != 0) {
				t.Errorf("Decode(%q) = %v, %v, want %v", tt.input, got, ok, tt.want)
			}
		})
	}
}

func TestWordBoundaries(t *testing.T) {
	text := []rune("foo  bar.baz_1 qux")

	tests := []struct {
		name       string
		offset     int
		start, end int
	}{
		{name: "start of text", offset: 0, start: 0, end: 3},
		{name: "inside a word", offset: 2, start: 0, end: 3},
		{name: "after a word", offset: 3, start: 0, end: 8},
		{name: "after spaces", offset: 5, start: 0, end: 8},
		{name: "after punctuation", offset: 9, start: 8, end: 14},
		{name: "after word with underscore", offset: 14, start: 9, end: 18},
		{name: "end of text", offset: 18, start: 15, end: 18},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := WordStart(text, tt.offset); got != tt.start {
				t.Errorf("WordStart(%d) = %d, want %d", tt.offset, got, tt.start)
			}

			if got := WordEnd(text, tt.offset); got != tt.end {
				t.Errorf("WordEnd(%d) = %d, want %d", tt.offset, got, tt.end)
			}
		})
	}
}

func TestActionEdit(t *testing.T) {
	tests := []struct {
		name         string
		action       Action
		text         string
		cursor       int
		from, to, at int
		ok           bool
	}{
		{name: "back over a word", action: DeleteWordBack, text: "foo bar", cursor: 7, from: 4, to: 7, at: 4, ok: true},
		{name: "back over punctuation", action: DeleteWordBack, text: "foo bar.", cursor: 8, from: 7, to: 8, at: 7, ok: true},
		{name: "back at the start", action: DeleteWordBack, text: "foo", cursor: 0},
		{name: "forward over a word", action: DeleteWordForward, text: "foo bar", cursor: 0, from: 0, to: 3, at: 0, ok: true},
		{name: "forward at the end", action: DeleteWordForward, text: "foo", cursor: 3},
		{name: "emoji counts two units", action: DeleteWordBack, text: "a 😀b", cursor: 4, from: 2, to: 4, at: 2, ok: true},
		{name: "document start", action: DocStart, text: "a\nb", cursor: 3, from: 3, to: 3, at: 0, ok: true},
		{name: "document end", action: DocEnd, text: "a\nb", cursor: 0, from: 0, to: 0, at: 3, ok: true},
		{name: "already at the end", action: DocEnd, text: "ab", cursor: 2},
		{name: "undo is not an edit", action: Undo, text: "ab", cursor: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			edit, ok := ActionEdit(tt.action, tt.text, tt.cursor)
			if ok != tt.ok || (ok && (edit.From != tt.from || edit.To != tt.to || edit.Cursor != tt.at || edit.Text != "")) {
				t.Errorf("ActionEdit = %+v, %v; want %d..%d cursor %d, %v", edit, ok, tt.from, tt.to, tt.at, tt.ok)
			}
		})
	}
}
