package editor

import (
	"strings"
	"testing"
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

func TestBlockLabelAndToken(t *testing.T) {
	block := Block{N: 3}

	if got, want := block.Label(), " ▣ image #3 "; got != want {
		t.Errorf("Label = %q, want %q", got, want)
	}

	if got, want := block.Width(), 12; got != want {
		t.Errorf("Width = %d, want %d", got, want)
	}

	if got, want := block.Token(), "▣ image #3"; got != want || strings.Contains(got, "\u00a0") {
		t.Errorf("Token = %q, want %q", got, want)
	}
}

func TestBlockAtCountsStartNotEnd(t *testing.T) {
	blocks := Blocks("ab " + imgPath)
	end := 3 + len(imgPath)

	tests := []struct {
		name   string
		offset int
		want   bool
	}{
		{"before", 2, false},
		{"at the start", 3, true},
		{"inside", 10, true},
		{"last unit", end - 1, true},
		{"at the end", end, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			block, ok := BlockAt(blocks, tt.offset)
			if ok != tt.want || (ok && block.N != 1) {
				t.Errorf("BlockAt(%d) = %+v, %v, want found=%v", tt.offset, block, ok, tt.want)
			}
		})
	}
}

func TestSnapMovesInsideOffsetsToTheEdge(t *testing.T) {
	blocks := Blocks("ab" + imgPath + "cd")
	end := 2 + len([]rune(imgPath))

	tests := []struct {
		name    string
		at, dir int
		want    int
	}{
		{"outside stays", 1, 1, 1},
		{"block start stays", 2, 1, 2},
		{"inside going left", 10, -1, 2},
		{"inside going right", 10, 1, end},
		{"block end stays", end, -1, end},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := snap(blocks, tt.at, tt.dir); got != tt.want {
				t.Errorf("snap(%d, %d) = %d, want %d", tt.at, tt.dir, got, tt.want)
			}
		})
	}
}

func TestBlockAtCellFindsTheBlockUnderTheCell(t *testing.T) {
	text := "a " + imgPath + " b"
	width := Block{N: 1}.Width()

	tests := []struct {
		name     string
		row, col int
		want     bool
	}{
		{"on the text before", 0, 0, false},
		{"first cell of the block", 0, 2, true},
		{"last cell of the block", 0, 2 + width - 1, true},
		{"just after the block", 0, 2 + width, false},
		{"another row", 1, 2, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			block, ok := BlockAtCell(text, 0, 80, tt.row, tt.col)
			if ok != tt.want || (ok && block.N != 1) {
				t.Errorf("BlockAtCell = %+v, %v, want found=%v", block, ok, tt.want)
			}
		})
	}
}

func TestReplaceBlocksNumbersFromOne(t *testing.T) {
	got := ReplaceBlocks("x "+imgPath+" y "+imgPath, Block.Token)

	if want := "x ▣ image #1 y ▣ image #2"; got != want {
		t.Errorf("ReplaceBlocks = %q, want %q", got, want)
	}

	if got := ReplaceBlocks("no images", Block.Token); got != "no images" {
		t.Errorf("text without images changed to %q", got)
	}
}
