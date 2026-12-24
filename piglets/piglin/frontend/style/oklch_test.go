package style

import (
	"math"
	"testing"
)

func TestOKLCH_RoundTrips(t *testing.T) {
	t.Parallel()

	for _, hex := range []string{"#000000", "#ffffff", "#7c5cff", "#ff0000", "#00a86b", "#181818"} {
		rgb, _ := parseHex(hex)
		if got := hexOfRGB(toOKLCH(rgb).rgb()); got != hex {
			t.Errorf("%s came back as %s", hex, got)
		}
	}
}

func TestOKLCH_ALostColourLosesOnlyChroma(t *testing.T) {
	t.Parallel()

	wide := oklch{L: 0.6, C: 0.4, H: 150}

	got := toOKLCH(wide.rgb())
	if math.Abs(got.L-wide.L) > 0.01 || math.Abs(got.H-wide.H) > 2 || got.C >= wide.C {
		t.Errorf("%v in the gamut is %v", wide, got)
	}
}

func TestContrast_Ends(t *testing.T) {
	t.Parallel()

	black, white := [3]int{}, [3]int{255, 255, 255}
	if got := contrast(black, white); math.Abs(got-21) > 0.01 || contrast(white, black) != got {
		t.Errorf("black on white = %.2f", got)
	}
}
