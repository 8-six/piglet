package editor

import "testing"

func TestUnitsCountUTF16(t *testing.T) {
	tests := []struct {
		text string
		want int
	}{
		{"", 0},
		{"abc", 3},
		{"é", 1},
		{"😀", 2},
	}

	for _, tt := range tests {
		if got := units([]rune(tt.text)); got != tt.want {
			t.Errorf("units(%q) = %d, want %d", tt.text, got, tt.want)
		}

		if got := len(units16([]rune(tt.text))); got != tt.want {
			t.Errorf("units16(%q) = %d, want %d", tt.text, got, tt.want)
		}

		if got := len(utf16Units(tt.text)); got != tt.want {
			t.Errorf("utf16Units(%q) = %d, want %d", tt.text, got, tt.want)
		}
	}
}
