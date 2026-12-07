package crushcheckpoints

import (
	"strings"
	"testing"
)

func TestPromptLine(t *testing.T) {
	tests := []struct {
		name string
		in   string
		n    int
		want string
	}{
		{"cuts by runes", "ação " + strings.Repeat("é", 70), 10, "ação éééé…"},
		{"joins lines", "fix\n  the   bug", 40, "fix the bug"},
		{"empty", "  ", 10, "(no prompt)"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := promptLine(tt.in, tt.n); got != tt.want {
				t.Errorf("Line = %q, want %q", got, tt.want)
			}
		})
	}
}
