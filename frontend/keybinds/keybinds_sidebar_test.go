package keybinds

import "testing"

func TestTogglesSidebar(t *testing.T) {
	tests := []struct {
		name, input string
		want        bool
	}{
		{"lower", "\x1b[115;6u", true},
		{"upper", "\x1b[83;6u", true},
		{"ctrl+s", "\x1b[115;5u", false},
		{"plain s", "s", false},
		{"release", "\x1b[115;6:3u", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := TogglesSidebar(tt.input); got != tt.want {
				t.Errorf("TogglesSidebar(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}
