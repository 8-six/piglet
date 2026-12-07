package style

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func palette() Palette { return Palette{Primary: "#ff0000"} }

func TestSparkline(t *testing.T) {
	tests := []struct {
		name    string
		samples []float64
		width   int
		want    string
	}{
		{"padded with the track", []float64{1, 4, 8}, 6, "░░░▂▅█"},
		{"trimmed to the width", []float64{1, 4, 8}, 2, "▅█"},
		{"flat", []float64{0, 0}, 5, "░░░▁▁"},
		{"empty is all track", nil, 4, "░░░░"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ansi.Strip(Sparkline(palette(), tt.samples, tt.width)); got != tt.want {
				t.Errorf("Sparkline = %q, want %q", got, tt.want)
			}
		})
	}
}
