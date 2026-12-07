package editor

import (
	"testing"

	"github.com/8-six/pig-crush/frontend/keys"
)

func TestFieldPress(t *testing.T) {
	tests := []struct {
		name       string
		text       string
		cursor     int // runes; the anchor starts equal
		anchor     int
		key        keys.Key
		wantText   string
		wantCursor int
		wantAnchor int
	}{
		{"shift right selects", "hello", 1, 1, keys.Key{Name: keys.Right, Shift: true}, "hello", 2, 1},
		{"shift left extends back", "hello", 3, 3, keys.Key{Name: keys.Left, Shift: true}, "hello", 2, 3},
		{"left collapses to start", "hello", 4, 1, keys.Key{Name: keys.Left}, "hello", 1, 1},
		{"right collapses to end", "hello", 1, 4, keys.Key{Name: keys.Right}, "hello", 4, 4},
		{
			"ctrl shift right selects a word", "foo bar", 0, 0,
			keys.Key{Name: keys.Right, Shift: true, Ctrl: true},
			"foo bar", 3, 0,
		},
		{
			"ctrl shift left selects a word", "foo bar", 7, 7,
			keys.Key{Name: keys.Left, Shift: true, Ctrl: true},
			"foo bar", 4, 7,
		},
		{"shift home selects to the line start", "ab\ncd", 4, 4, keys.Key{Name: keys.Home, Shift: true}, "ab\ncd", 3, 4},
		{"shift end selects to the line end", "ab\ncd", 3, 3, keys.Key{Name: keys.End, Shift: true}, "ab\ncd", 5, 3},
		{
			"ctrl shift home selects to the start", "ab\ncd", 4, 4,
			keys.Key{Name: keys.Home, Shift: true, Ctrl: true},
			"ab\ncd", 0, 4,
		},
		{"shift up keeps the column", "abc\nde", 6, 6, keys.Key{Name: keys.Up, Shift: true}, "abc\nde", 2, 6},
		{"shift down goes to the end on the last line", "abc", 1, 1, keys.Key{Name: keys.Down, Shift: true}, "abc", 3, 1},
		{"typing replaces the selection", "hello", 4, 1, keys.Key{Name: keys.Text, Text: "X"}, "hXo", 2, 2},
		{"backspace deletes the selection", "hello", 4, 1, keys.Key{Name: keys.Backspace}, "ho", 1, 1},
		{"delete deletes the selection", "hello", 1, 4, keys.Key{Name: keys.Delete}, "ho", 1, 1},
		{"backspace deletes one rune", "héllo", 2, 2, keys.Key{Name: keys.Backspace}, "hllo", 1, 1},
		{"ctrl+w deletes a word", "foo bar", 7, 7, keys.Key{Name: keys.Text, Text: "w", Ctrl: true}, "foo ", 4, 4},
		{"ctrl+u deletes to the line start", "ab\ncd", 4, 4, keys.Key{Name: keys.Text, Text: "u", Ctrl: true}, "ab\nd", 3, 3},
		{"alt+backspace deletes a word", "foo bar", 7, 7, keys.Key{Name: keys.Backspace, Alt: true}, "foo ", 4, 4},
		{"emoji is one rune", "a😀b", 3, 3, keys.Key{Name: keys.Left}, "a😀b", 2, 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := Field{Text: []rune(tt.text), Cursor: tt.cursor, Anchor: tt.anchor, Multiline: true}

			if !f.Press(tt.key) {
				t.Fatal("key not taken")
			}

			if f.String() != tt.wantText || f.Cursor != tt.wantCursor || f.Anchor != tt.wantAnchor {
				t.Errorf("got %q cursor %d anchor %d; want %q %d %d",
					f.String(), f.Cursor, f.Anchor, tt.wantText, tt.wantCursor, tt.wantAnchor)
			}
		})
	}
}

func TestFieldEditUsesUTF16(t *testing.T) {
	f := FieldAt("a😀bc", 3, 3) // 😀 is two units
	if f.Cursor != 2 {
		t.Fatalf("cursor = %d runes, want 2", f.Cursor)
	}

	f.Cursor, f.Anchor = 3, 1
	f.Insert("Z")

	edit, changed := f.Edit("a😀bc")
	if !changed || edit.From != 1 || edit.To != 4 || edit.Text != "Z" || edit.Cursor != 2 || edit.Len != 5 {
		t.Errorf("edit = %+v changed %v", edit, changed)
	}
}

func TestFieldSelected(t *testing.T) {
	f := FieldAt("hello world", 5, 0)
	if got := f.Selected(); got != "hello" {
		t.Errorf("Selected = %q", got)
	}
}

func TestFieldTreatsBlockAsOneCell(t *testing.T) {
	text := "ab" + imgPath + "cd"
	end := 2 + len([]rune(imgPath))

	tests := []struct {
		name       string
		cursor     int
		key        keys.Key
		wantText   string
		wantCursor int
	}{
		{"right jumps over", 2, keys.Key{Name: keys.Right}, text, end},
		{"left jumps over", end, keys.Key{Name: keys.Left}, text, 2},
		{"backspace removes all", end, keys.Key{Name: keys.Backspace}, "abcd", 2},
		{"delete removes all", 2, keys.Key{Name: keys.Delete}, "abcd", 2},
		{"ctrl+backspace removes it", end, keys.Key{Name: keys.Backspace, Ctrl: true}, "abcd", 2},
		{"backspace elsewhere is one rune", 2, keys.Key{Name: keys.Backspace}, "a" + imgPath + "cd", 1},
		{"shift right selects whole", 2, keys.Key{Name: keys.Right, Shift: true}, text, end},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := Field{Text: []rune(text), Cursor: tt.cursor, Anchor: tt.cursor, Blocks: true}
			f.Press(tt.key)

			if f.String() != tt.wantText || f.Cursor != tt.wantCursor {
				t.Errorf("text %q cursor %d, want %q cursor %d", f.String(), f.Cursor, tt.wantText, tt.wantCursor)
			}
		})
	}

	selected := Field{Text: []rune(text), Cursor: 2, Anchor: 2, Blocks: true}
	selected.Press(keys.Key{Name: keys.Right, Shift: true})
	selected.Press(keys.Key{Name: keys.Backspace})

	if selected.String() != "abcd" {
		t.Errorf("deleting a selected block left %q", selected.String())
	}
}
