package working

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func themed() style.Palette {
	return style.Palette{
		style.Primary: "#ff0000", style.Secondary: "#0000ff", style.FgBase: "#ffffff",
		style.FgSubtle: "#888888", style.FgMoreSubtle: "#555555",
	}
}

func TestPresetsListEverything(t *testing.T) {
	want := []string{"shimmer", "waves", "dna", "cylon", "snake", "dots", "pulse", "none"}
	if got := Presets(); !slices.Equal(got, want) {
		t.Errorf("Presets() = %v, want %v", got, want)
	}
}

func TestNormalize(t *testing.T) {
	tests := map[string]string{"": "shimmer", "x": "shimmer", "waves": "waves", "none": "none"}

	for in, want := range tests {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}

	if Animated("none") || !Animated("") || !Animated("dna") {
		t.Error("only none stands still")
	}
}

func TestFramesAnimateAndKeepTheLabel(t *testing.T) {
	for _, palette := range map[string]style.Palette{"themed": themed(), "system": {}} {
		for _, preset := range Presets() {
			seen := map[string]bool{}

			for tick := range 60 {
				frame := Frame(palette, preset, "Busy", tick)
				if !strings.Contains(ansi.Strip(frame), "Busy") {
					t.Fatalf("%s tick %d: label missing in %q", preset, tick, frame)
				}

				seen[frame] = true
			}

			if animated := len(seen) > 1; animated != Animated(preset) {
				t.Errorf("%s: %d distinct frames, Animated = %v", preset, len(seen), Animated(preset))
			}
		}
	}
}

func TestSystemPaletteStillMoves(t *testing.T) {
	for _, preset := range []string{Shimmer, Pulse, Waves, Cylon} {
		a, b := Frame(style.Palette{}, preset, "Busy", 1), Frame(style.Palette{}, preset, "Busy", 7)
		if a == b {
			t.Errorf("%s does not change without colours", preset)
		}
	}
}

func TestFrameIsPeriodic(t *testing.T) {
	// Each preset repeats after a bounded number of ticks, so the frame counter may grow without limit.
	for _, preset := range Presets() {
		if Frame(themed(), preset, "Busy", 0) != Frame(themed(), preset, "Busy", 2*3*5*7*23*40) {
			t.Errorf("%s is not periodic over its frames", preset)
		}
	}
}

func TestDefaultLabel(t *testing.T) {
	if got := ansi.Strip(Frame(themed(), Dots, "", 0)); !strings.HasSuffix(got, DefaultLabel) {
		t.Errorf("Frame without label = %q", got)
	}
}

func TestBounce(t *testing.T) {
	got := make([]int, 0, 8)

	for tick := range 8 {
		got = append(got, bounce(tick, 3))
	}

	if want := []int{0, 1, 2, 3, 2, 1, 0, 1}; !slices.Equal(got, want) {
		t.Errorf("bounce = %v, want %v", got, want)
	}
}

func TestSpinnerTurnsAndStaysStillWhenNone(t *testing.T) {
	p := style.Palette{}

	if a, b := Spinner(p, Shimmer, 0), Spinner(p, Shimmer, 1); a == b {
		t.Errorf("spinner frames 0 and 1 are both %q", a)
	}

	if got := Spinner(p, None, 3); got != Spinner(p, None, 4) {
		t.Errorf("none preset must not turn, got %q", got)
	}
}
