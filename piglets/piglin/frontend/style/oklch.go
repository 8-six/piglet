package style

import (
	"fmt"
	"math"
)

// oklch is a colour in OKLCH: lightness 0 to 1, chroma, and hue in degrees.
type oklch struct{ L, C, H float64 }

// toOKLCH converts an sRGB colour.
//
//nolint:mnd // the coefficients of the colour space
func toOKLCH(rgb [3]int) oklch {
	r, g, b := linear(rgb[0]), linear(rgb[1]), linear(rgb[2])

	l := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	m := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	s := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)

	light := 0.2104542553*l + 0.7936177850*m - 0.0040720468*s
	x := 1.9779984951*l - 2.4285922050*m + 0.4505937099*s
	y := 0.0259040371*l + 0.7827717662*m - 0.8086757660*s

	hue := math.Atan2(y, x) * 180 / math.Pi
	if hue < 0 {
		hue += 360
	}

	return oklch{L: light, C: math.Hypot(x, y), H: hue}
}

// rgb is the colour in sRGB. A colour outside the gamut loses chroma, never lightness or hue.
func (c oklch) rgb() [3]int {
	if out, ok := c.convert(); ok {
		return out
	}

	const steps = 12

	low, high := 0.0, c.C

	for range steps {
		half := (low + high) / 2 //nolint:mnd // the middle
		if _, ok := (oklch{L: c.L, C: half, H: c.H}).convert(); ok {
			low = half
		} else {
			high = half
		}
	}

	out, _ := oklch{L: c.L, C: low, H: c.H}.convert() // the clamped colour at the edge of the gamut

	return out
}

// convert is the colour in sRGB, clamped, and whether it was inside the gamut.
//
//nolint:mnd // the coefficients of the colour space
func (c oklch) convert() (rgb [3]int, inside bool) {
	sin, cos := math.Sincos(c.H * math.Pi / 180)
	x, y := c.C*cos, c.C*sin

	l := cube(c.L + 0.3963377774*x + 0.2158037573*y)
	m := cube(c.L - 0.1055613458*x - 0.0638541728*y)
	s := cube(c.L - 0.0894841775*x - 1.2914855480*y)

	const slack = 0.0005

	inside = true

	for i, v := range [3]float64{
		4.0767416621*l - 3.3077115913*m + 0.2309699292*s,
		-1.2684380046*l + 2.6097574011*m - 0.3413193965*s,
		-0.0041960863*l - 0.7034186147*m + 1.7076147010*s,
	} {
		inside = inside && v >= -slack && v <= 1+slack
		rgb[i] = encoded(v)
	}

	return rgb, inside
}

func cube(v float64) float64 { return v * v * v }

const topChannel = 255

// linear is a channel's light, 0 to 1.
//
//nolint:mnd // the sRGB curve
func linear(channel int) float64 {
	c := float64(channel) / topChannel
	if c <= 0.04045 {
		return c / 12.92
	}

	return math.Pow((c+0.055)/1.055, 2.4)
}

// encoded is the channel of an amount of light, clamped to what a channel holds.
//
//nolint:mnd // the sRGB curve
func encoded(light float64) int {
	light = min(max(light, 0), 1)

	c := 12.92 * light
	if light > 0.0031308 {
		c = 1.055*math.Pow(light, 1/2.4) - 0.055
	}

	return int(math.Round(c * topChannel))
}

// luminance is WCAG's relative luminance, 0 for black and 1 for white.
func luminance(rgb [3]int) float64 {
	return 0.2126*linear(rgb[0]) + 0.7152*linear(rgb[1]) + 0.0722*linear(rgb[2])
}

// contrast is WCAG's contrast ratio of two colours, 1 to 21.
func contrast(a, b [3]int) float64 {
	const flare = 0.05 // the light the screen reflects

	x, y := luminance(a), luminance(b)

	return (max(x, y) + flare) / (min(x, y) + flare)
}

func hexOfRGB(rgb [3]int) string { return fmt.Sprintf("#%02x%02x%02x", rgb[0], rgb[1], rgb[2]) }
