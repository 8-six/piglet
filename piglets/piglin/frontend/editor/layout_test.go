package editor

import (
	"slices"
	"testing"
)

func TestWords_StopAtClassChanges(t *testing.T) {
	text := []rune("go_1 -> x  ")

	for _, tt := range []struct{ offset, start, end int }{{0, 0, 4}, {4, 0, 7}, {11, 8, 11}, {99, 8, 11}} {
		if got := WordStart(text, tt.offset); got != tt.start {
			t.Errorf("WordStart(%d) = %d", tt.offset, got)
		}

		if got := WordEnd(text, tt.offset); got != tt.end {
			t.Errorf("WordEnd(%d) = %d", tt.offset, got)
		}
	}
}

func TestWrap_PlacesTheCursorAcrossRows(t *testing.T) {
	lay := Wrap("abcd\n😀e", 7, 3)

	if !slices.Equal(lay.Rows, []string{"abc", "d", "😀e"}) || !slices.Equal(lay.Starts, []int{0, 3, 5}) {
		t.Fatalf("rows = %q, starts %v", lay.Rows, lay.Starts)
	}

	if lay.CursorRow != 2 || lay.CursorCol != 2 {
		t.Errorf("cursor = %d,%d", lay.CursorRow, lay.CursorCol)
	}

	if lay = Wrap("abc", 3, 3); lay.CursorRow != 1 || lay.CursorCol != 0 || len(lay.Rows) != 2 {
		t.Errorf("full row = %+v", lay)
	}
}

func TestWrap_BreaksBetweenWords(t *testing.T) {
	for text, want := range map[string][]string{
		"one two three":  {"one two ", "three"},
		"one abcdefghij": {"one ", "abcdefgh", "ij"},
		"a  bb cccc dd":  {"a  bb ", "cccc dd"},
	} {
		lay := Wrap(text, len(text), 8)
		if !slices.Equal(lay.Rows, want) || lay.CursorRow != len(want)-1 {
			t.Errorf("%q = %q with the cursor in row %d, want %q", text, lay.Rows, lay.CursorRow, want)
		}
	}
}

func TestWrapBlocks_KeepsAnImageInOneAtom(t *testing.T) {
	lay := WrapBlocks("a "+imageFile, 0, 40)

	atoms := lay.Atoms[0]
	if len(atoms) != 2 || atoms[1].Block == nil || atoms[1].Start != 2 {
		t.Fatalf("atoms = %+v", atoms)
	}

	block, ok := BlockAtCell("a "+imageFile, 0, 40, 0, 0, 3)
	if !ok || block.N != 1 || block.Path != imageFile {
		t.Errorf("block = %+v, %v", block, ok)
	}

	for _, at := range [][2]int{{0, 0}, {5, 0}, {-1, 0}} {
		if _, ok = BlockAtCell("a "+imageFile, 0, 40, 0, at[0], at[1]); ok {
			t.Errorf("a block at %v", at)
		}
	}

	if got := ReplaceBlocks(imageFile+" "+imageFile, Block.Token); got != "image #1 image #2" {
		t.Errorf("replaced = %q", got)
	}
}

func TestWindow_KeepsTheCursorVisible(t *testing.T) {
	for _, tt := range [][4]int{{3, 0, 0, 3}, {10, 0, 0, 5}, {10, 7, 3, 8}, {10, 9, 5, 10}} {
		if from, to := window(tt[0], tt[1], 5); from != tt[2] || to != tt[3] {
			t.Errorf("window(%d, %d) = %d, %d", tt[0], tt[1], from, to)
		}
	}
}
