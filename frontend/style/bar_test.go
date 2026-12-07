package style

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestLimitToken(t *testing.T) {
	tests := []struct {
		percent float64
		want    Token
	}{
		{0, Success},
		{79.9, Success},
		{80, Warning},
		{89.9, Warning},
		{90, Error},
		{100, Error},
	}

	for _, tt := range tests {
		if got := LimitToken(tt.percent); got != tt.want {
			t.Errorf("LimitToken(%v) = %q, want %q", tt.percent, got, tt.want)
		}
	}
}

func TestBar(t *testing.T) {
	tests := []struct {
		name    string
		percent float64
		width   int
		want    string
	}{
		{"empty", 0, 4, "░░░░"},
		{"half", 50, 4, "██░░"},
		{"rounds to the nearest cell", 37, 4, "█░░░"},
		{"full", 100, 4, "████"},
		{"over full is clamped", 250, 4, "████"},
		{"negative is clamped", -5, 4, "░░░░"},
		{"no width", 50, 0, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ansi.Strip(Bar(Palette{}, tt.percent, tt.width, Success)); got != tt.want {
				t.Errorf("Bar = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBarPaintsFillInTheTokenAndTrackDim(t *testing.T) {
	p := Palette{Success: "#00ff00"}

	got := Bar(p, 50, 2, Success)
	want := "\x1b[38;2;0;255;0m█\x1b[39m\x1b[2m░\x1b[22m"

	if got != want {
		t.Errorf("Bar = %q, want %q", got, want)
	}
}
