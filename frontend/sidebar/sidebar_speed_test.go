package sidebar

import (
	"strings"
	"testing"
)

func TestSpeedBlockShowsTheLatestSpeedAndDetailsWhenOpen(t *testing.T) {
	stats := &Stats{Speeds: []float64{5, 19.74}, Avg: 12.3, Peak: 125, Out: 4200}

	closed := plain(speedBlock(palette(), stats, 40, blockState{}))
	if len(closed) != 2 || closed[0] != "SPEED" || closed[1] != "19.7 tok/s" {
		t.Errorf("closed = %q", closed)
	}

	open := plain(speedBlock(palette(), stats, 40, blockState{open: true}))
	if len(open) != 5 || !strings.Contains(open[2], "avg 12.3") || !strings.Contains(open[3], "peak 125") {
		t.Errorf("open = %q", open)
	}
}

func TestSpeedBlockMarksAPredictionAndShowsADashWithoutData(t *testing.T) {
	guess := plain(speedBlock(palette(), &Stats{Speeds: []float64{8}}, 40, blockState{guess: true}))
	if guess[1] != "~8.0 tok/s" {
		t.Errorf("guess = %q, want a tilde", guess[1])
	}

	empty := plain(speedBlock(palette(), &Stats{}, 40, blockState{}))
	if empty[1] != dash {
		t.Errorf("empty = %q, want a dash", empty[1])
	}
}
