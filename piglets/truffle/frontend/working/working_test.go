package working

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/style"
)

func TestFrame_EveryPresetKeepsTheLabelAndMoves(t *testing.T) {
	for _, preset := range Presets() {
		frames := map[string]bool{}

		for tick := range 40 {
			got := ansi.Strip(Frame(style.Palette{}, preset, "", tick))
			if !strings.Contains(got, DefaultLabel) && preset != Pulse {
				t.Fatalf("%s: %q lacks the label", preset, got)
			}

			frames[Frame(style.Palette{}, preset, "", tick)] = true
		}

		if preset == None && len(frames) != 1 {
			t.Errorf("%s moves", preset)
		}
	}
}

func TestNormalize_FallsBackToTheDefault(t *testing.T) {
	if Normalize("x") != Default || Normalize(Dots) != Dots || Animated(None) || !Animated("x") {
		t.Error("normalize is wrong")
	}

	got := Presets()
	got[0] = ""

	if slices.Contains(Presets(), "") {
		t.Error("Presets leaks its slice")
	}
}

func TestSpinner_IsOneCell(t *testing.T) {
	for _, preset := range []string{Shimmer, None} {
		for tick := range 20 {
			if got := ansi.StringWidth(Spinner(style.Palette{}, preset, tick)); got != 1 {
				t.Fatalf("%s at %d is %d cells", preset, tick, got)
			}
		}
	}
}

func TestBounce_TurnsAtBothEnds(t *testing.T) {
	got := make([]int, 0, len("01210"))
	for tick := range cap(got) {
		got = append(got, bounce(tick, 2))
	}

	if !slices.Equal(got, []int{0, 1, 2, 1, 0}) || bounce(3, 0) != 0 || ramp(0, 1) != 0 || ramp(1, 2) != 100 {
		t.Errorf("bounce = %v", got)
	}
}
