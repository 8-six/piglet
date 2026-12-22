package style

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestBar_ClampsAndRounds(t *testing.T) {
	for percent, want := range map[float64]string{-5: "░░░░", 0: "░░░░", 50: "██░░", 200: "████"} {
		if got := ansi.Strip(Bar(Palette{}, percent, 4, Accent)); got != want {
			t.Errorf("Bar(%v) = %q, want %q", percent, got, want)
		}
	}
}

func TestNumbers_AreShort(t *testing.T) {
	if Compact(1500) != Short(1500) || Compact(12) != "12" || Percent(50) != "50%" {
		t.Errorf("numbers = %q %q %q", Compact(1500), Compact(12), Percent(50))
	}
}
