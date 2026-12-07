package crushask

import (
	"strings"
	"testing"
)

func TestFooterJoinsPairsAndNeverSplitsOne(t *testing.T) {
	hints := []hint{{"↑↓", "move"}, {"enter", "choose"}, {"esc", "dismiss"}}

	tests := []struct {
		name  string
		width int
		want  []string
	}{
		{"fits on one row", 80, []string{"↑↓ move • enter choose • esc dismiss"}},
		{"wraps by pairs", 24, []string{"↑↓ move • enter choose", "esc dismiss"}},
		{"one pair a row", 5, []string{"↑↓ move", "enter choose", "esc dismiss"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := footer(nil, hints, tt.width); strings.Join(got, "|") != strings.Join(tt.want, "|") {
				t.Errorf("footer = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFooterKeyIsBoldAndItsLabelIsNot(t *testing.T) {
	p := paint(func(_, text string, _ bool) string { return text })

	got := footer(p, []hint{{"esc", "dismiss"}}, 80)[0]
	if !strings.HasPrefix(got, "\x1b[1mesc\x1b[22m dismiss") {
		t.Errorf("footer = %q, want the key bold and the label plain", got)
	}
}
