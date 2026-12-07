package dialog

import "testing"

func TestBlockTabAt(t *testing.T) {
	b := Block{TabRow: 1, Tabs: [][2]int{{2, 8}, {10, 16}}}

	tests := []struct {
		row, column, want int
	}{
		{1, 2, 0}, {1, 7, 0}, {1, 8, -1}, {1, 10, 1}, {1, 15, 1}, {1, 16, -1}, {0, 3, -1}, {2, 3, -1},
	}

	for _, tt := range tests {
		if got := b.TabAt(tt.row, tt.column); got != tt.want {
			t.Errorf("TabAt(%d, %d) = %d, want %d", tt.row, tt.column, got, tt.want)
		}
	}

	if got := (Block{}).TabAt(0, 0); got != -1 {
		t.Errorf("a block with no tabs answered %d", got)
	}
}
