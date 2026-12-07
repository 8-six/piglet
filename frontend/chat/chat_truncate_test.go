package chat

import (
	"slices"
	"strconv"
	"testing"
)

func numbered(n int) []string {
	lines := make([]string, n)
	for i := range lines {
		lines[i] = strconv.Itoa(i + 1)
	}

	return lines
}

func TestCollapse(t *testing.T) {
	tests := []struct {
		name       string
		count      int
		wantKept   int
		wantHidden int
		wantFirst  string
	}{
		{name: "fits", count: 10, wantKept: 10},
		{name: "one over is shown whole", count: 11, wantKept: 11},
		{name: "two over hides two", count: 12, wantKept: 10, wantHidden: 2, wantFirst: "1"},
		{name: "long", count: 30, wantKept: 10, wantHidden: 20, wantFirst: "1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kept, hidden := collapse(numbered(tt.count), collapsedLines)
			if len(kept) != tt.wantKept || hidden != tt.wantHidden {
				t.Fatalf("kept %d hidden %d, want %d and %d", len(kept), hidden, tt.wantKept, tt.wantHidden)
			}

			if tt.wantFirst != "" && kept[0] != tt.wantFirst {
				t.Errorf("first kept = %q, want %q", kept[0], tt.wantFirst)
			}
		})
	}
}

func TestCollapseTailKeepsTheEnd(t *testing.T) {
	kept, hidden := collapseTail(numbered(30), collapsedLines)

	if hidden != 20 || !slices.Equal(kept, numbered(30)[20:]) {
		t.Errorf("kept %v hidden %d", kept, hidden)
	}
}

func TestHiddenHint(t *testing.T) {
	if got, want := hiddenHint(5), "… (5 lines hidden) [click or space to expand]"; got != want {
		t.Errorf("hint = %q, want %q", got, want)
	}
}
