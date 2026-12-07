package editor

import (
	"strings"
	"testing"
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

func TestWindowKeepsTheCursorRowInView(t *testing.T) {
	tests := []struct {
		name                string
		total, cursorRow, h int
		wantFrom, wantTo    int
	}{
		{"fits", 3, 2, 5, 0, 3},
		{"cursor at the top", 20, 0, 5, 0, 5},
		{"cursor below the window", 20, 9, 5, 5, 10},
		{"cursor on the last row", 20, 19, 5, 15, 20},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			from, to := window(tt.total, tt.cursorRow, tt.h)
			if from != tt.wantFrom || to != tt.wantTo {
				t.Errorf("window = [%d, %d), want [%d, %d)", from, to, tt.wantFrom, tt.wantTo)
			}
		})
	}
}

func TestWrapStartsAreUTF16Offsets(t *testing.T) {
	lay := Wrap("ab😀cd", 0, 3)

	want := []int{0, 2, 5}
	if len(lay.Starts) != len(want) {
		t.Fatalf("rows %q starts %v, want %v", lay.Rows, lay.Starts, want)
	}

	for i := range want {
		if lay.Starts[i] != want[i] {
			t.Errorf("rows %q starts %v, want %v (the emoji is two units)", lay.Rows, lay.Starts, want)

			break
		}
	}
}
