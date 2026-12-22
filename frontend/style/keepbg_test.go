package style

import "testing"

const plain = "abc"

func TestPalette_KeepsBackgrounds(t *testing.T) {
	t.Parallel()

	tests := []struct{ name, in, want string }{
		{"plain", plain, plain},
		{"fg only", "\x1b[38;2;1;2;3m" + plain + "\x1b[39m", plain},
		{"bg kept", "\x1b[48;2;4;5;6m\x1b[1m" + plain + "\x1b[22m\x1b[49m", "\x1b[48;2;4;5;6m" + plain + "\x1b[49m"},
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
