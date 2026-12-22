package pigbase24

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// scheme is one embedded Base24 scheme.
type scheme struct {
	Name    string            `yaml:"name"`
	Author  string            `yaml:"author"`
	Variant string            `yaml:"variant"`
	Palette map[string]string `yaml:"palette"`
}

// sRGB constants of the WCAG luminance and contrast formulas, and the width of a colour in hex.
const (
	hexDigits  = 6
	byteMask   = 0xff
	byteMax    = 255
	srgbKnee   = 0.03928
	srgbLinear = 12.92
	srgbOffset = 0.055
	srgbScale  = 1.055
	srgbGamma  = 2.4
	contrastLo = 0.05
	redShift   = 16
	greenShift = 8
)

// rgb is a colour with channels in 0..1.
type rgb [3]float64

// parseHex reads "#rrggbb" or "rrggbb".
func parseHex(hex string) (rgb, error) {
	text := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(text) != hexDigits {
		return rgb{}, fmt.Errorf("%w: %q", errColour, hex)
	}

	value, err := strconv.ParseUint(text, 16, 32)
	if err != nil {
		return rgb{}, fmt.Errorf("colour %q: %w", hex, err)
	}

	channel := func(shift uint) float64 { return float64(value>>shift&byteMask) / byteMax }

	return rgb{channel(redShift), channel(greenShift), channel(0)}, nil
}

func (c rgb) hex() string {
	channel := func(v float64) int { return int(math.Round(min(max(v, 0), 1) * byteMax)) }

	return fmt.Sprintf("#%02x%02x%02x", channel(c[0]), channel(c[1]), channel(c[2]))
}

// luminance is the WCAG relative luminance.
func (c rgb) luminance() float64 {
	lin := func(v float64) float64 {
		if v <= srgbKnee {
			return v / srgbLinear
		}

		return math.Pow((v+srgbOffset)/srgbScale, srgbGamma)
	}

	return 0.2126*lin(c[0]) + 0.7152*lin(c[1]) + 0.0722*lin(c[2])
}

// contrast is the WCAG contrast ratio, 1 to 21.
func contrast(a, b rgb) float64 {
	hi, lo := a.luminance(), b.luminance()
	if lo > hi {
		hi, lo = lo, hi
	}

	return (hi + contrastLo) / (lo + contrastLo)
}

// mix is a blended with b by t (0 gives a, 1 gives b).
func mix(a, b rgb, t float64) rgb {
	return rgb{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}
}

// ensure moves c toward fg in 5% steps until it reads on bg at the given ratio; fg itself is the last resort.
func ensure(c, bg, fg rgb, ratio float64) rgb {
	const step = 0.05

	for t := 0.0; t < 1; t += step {
		if candidate := mix(c, fg, t); contrast(candidate, bg) >= ratio {
			return candidate
		}
	}

	return fg
}
