package ctxwindow

import (
	"maps"
	"slices"
	"testing"
)

func sample() Data {
	return Data{
		Model: "m", Window: 100_000, Used: 40_000, Buffer: 10_000,
		Categories: []Category{
			{ID: "system", Label: "System Prompt", Tokens: 30_000},
			{ID: "user", Label: "User messages", Tokens: 9_990},
			{ID: "tiny", Label: "Tiny", Tokens: 10, Children: []Child{{Label: "read", Tokens: 10}}},
		},
	}
}

func TestCells(t *testing.T) {
	d := sample()

	tests := []struct {
		n    int
		want map[string]int
	}{
		{10, map[string]int{"system": 3, "user": 1, "tiny": 1, "free": 4, "buffer": 1}},
		{100, map[string]int{"system": 30, "user": 9, "tiny": 1, "free": 50, "buffer": 10}},
	}

	for _, tt := range tests {
		cells := d.Cells(tt.n)
		if len(cells) != tt.n {
			t.Fatalf("%d cells, want %d", len(cells), tt.n)
		}

		got := map[string]int{}
		for _, id := range cells {
			got[id]++
		}

		if !maps.Equal(got, tt.want) {
			t.Errorf("n=%d: cells per row = %v, want %v", tt.n, got, tt.want)
		}
	}

	if got := d.CellTokens(100); got != 1_000 {
		t.Errorf("cell tokens = %d, want 1000", got)
	}

	if (Data{}).Cells(10) != nil {
		t.Error("an empty window has no cells")
	}
}

func TestCellsOrderAndMinimum(t *testing.T) {
	cells := sample().Cells(20)

	if cells[len(cells)-1] != IDBuffer || !slices.Contains(cells, "tiny") {
		t.Errorf("cells = %v: want the buffer last and a cell for every row", cells)
	}
}

func TestPercentBasis(t *testing.T) {
	d := sample()

	if got := d.Percent(20_000, OfWindow); got != 20 {
		t.Errorf("window = %v", got)
	}

	if got := d.Percent(20_000, OfContent); got != 50 {
		t.Errorf("content = %v", got)
	}

	if (Data{}).Percent(5, OfWindow) != 0 {
		t.Error("an empty basis is 0")
	}
}
