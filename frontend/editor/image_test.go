package editor

import (
	"testing"

	"github.com/8-six/pig-crush/frontend/keys"
)

const imgPath = "/tmp/pi-clipboard-123e4567-e89b-12d3-a456-426614174000.png"

func TestBlocks(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []Block
	}{
		{"none", "see /tmp/other.png", nil},
		{"one", "a " + imgPath + " b", []Block{
			{From: 2, To: 2 + len(imgPath), RuneFrom: 2, RuneTo: 2 + len(imgPath), N: 1, Path: imgPath},
		}},
		{"two numbered in order", imgPath + "\n" + imgPath, []Block{
			{From: 0, To: len(imgPath), RuneFrom: 0, RuneTo: len(imgPath), N: 1, Path: imgPath},
			{
				From: len(imgPath) + 1, To: 2*len(imgPath) + 1, RuneFrom: len(imgPath) + 1, RuneTo: 2*len(imgPath) + 1,
				N: 2, Path: imgPath,
			},
		}},
		{"units after a wide rune", "é😀 " + imgPath, []Block{{
			From: 4, To: 4 + len(imgPath), RuneFrom: 3, RuneTo: 3 + len(imgPath), N: 1, Path: imgPath,
		}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Blocks(tt.text)
			if len(got) != len(tt.want) {
				t.Fatalf("Blocks = %+v, want %+v", got, tt.want)
			}

			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("block %d = %+v, want %+v", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestWrapBlocksMapsOffsetsToColumns(t *testing.T) {
	label := Block{N: 1}.Width()
	end := len("a ") + len(imgPath)

	tests := []struct {
		name    string
		cursor  int
		wantCol int
	}{
		{"before the block", 2, 2},
		{"inside shows at the start", 10, 2},
		{"after the block", end, 2 + label},
		{"after the text", end + 2, 2 + label + 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lay := WrapBlocks("a "+imgPath+" b", tt.cursor, 40)
			if len(lay.Rows) != 1 || lay.CursorRow != 0 || lay.CursorCol != tt.wantCol {
				t.Errorf("rows %q cursor (%d,%d), want col %d", lay.Rows, lay.CursorRow, lay.CursorCol, tt.wantCol)
			}
		})
	}

	if lay := Wrap(imgPath, 0, 100); lay.Rows[0] != imgPath {
		t.Errorf("blocks off must keep the path, got %q", lay.Rows[0])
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
