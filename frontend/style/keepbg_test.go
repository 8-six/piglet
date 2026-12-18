package style

import "testing"

func TestKeepBackgrounds(t *testing.T) {
	t.Parallel()

	tests := []struct{ name, in, want string }{
		{"plain", "abc", "abc"},
		{"fg only", "\x1b[38;2;1;2;3mabc\x1b[39m", "abc"},
		{"bg kept", "\x1b[48;2;4;5;6m\x1b[1mabc\x1b[22m\x1b[49m", "\x1b[48;2;4;5;6mabc\x1b[49m"},
		{"mixed", "\x1b[1;38;5;9;48;5;17mx\x1b[0m", "\x1b[48;5;17mx\x1b[49m"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := KeepBackgrounds(tt.in); got != tt.want {
				t.Errorf("KeepBackgrounds(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
