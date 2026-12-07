package crushcacheawareprune

import (
	"strings"
	"testing"
)

func TestBody(t *testing.T) {
	plain := func(_, text string) string { return text }

	tests := []struct {
		name            string
		summary, result string
		want            string
	}{
		{"summary then result", "found X\nin y.go", "Compressed 2.", "found X\nin y.go\nCompressed 2."},
		{"no summary shows the result", "", "done", "done"},
		{"nothing at all", "", "", "No output"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := strings.Join(cardBody(plain, tt.summary, tt.result), "\n"); got != tt.want {
				t.Errorf("body = %q, want %q", got, tt.want)
			}
		})
	}
}
