package style

import "math"

// targets are the contrast each token has with the background of its layer.
type targets struct {
	surface, hover, overlay, border, borderStrong    float64
	text, muted, subtle, disabled                    float64
	accent, accentText, selected, status, statusBand float64
}

//nolint:gochecknoglobals,mnd // the design kit's two tables
var (
	normalTargets = targets{
		surface: 1.12, hover: 1.22, overlay: 1.32, border: 1.55, borderStrong: 3,
		text: 12, muted: 5, subtle: 3.2, disabled: 2.2,
		accent: 3, accentText: 4.5, selected: 1.4, status: 4.5, statusBand: 1.3,
	}
	strictTargets = targets{
		surface: 1.2, hover: 1.35, overlay: 1.5, border: 2.2, borderStrong: 4.5,
		text: 15, muted: 7, subtle: 4.5, disabled: 3,
		accent: 3, accentText: 7, selected: 1.6, status: 7, statusBand: 1.3,
	}
)

// Hues and chromas of the design kit.
const (
	hueSuccess = 150
	hueWarning = 75
	hueDanger  = 27
	hueInfo    = 235

	tintedFrom  = 0.015 // a background with more chroma gives its own hue to the neutrals
	neutralTint = 0.012 // the accent's share in the neutrals of a grey background
	bandChroma  = 0.05  // the most chroma of a selection or a status band
	codeChroma  = 0.09
	dataChroma  = 0.13
	dataStep    = 45 // degrees between two series of data

	margin = 1.01 // for the rounding to 8 bits
)

// layer computes the tokens of one background: the page, or an overlay on it.
type layer struct {
	back    [3]int
	dark    bool // text is lighter than the background
	neutral oklch
	accent  oklch
	want    targets
}

// newLayer is a layer over back. Neutrals take the tint of page, which back lies on.
func newLayer(back, page, accent [3]int, want targets) layer {
	l := layer{back: back, accent: toOKLCH(accent), neutral: toOKLCH(page), want: want}

	// The side with more room for contrast, seen from the page, so that an overlay never flips it.
	l.dark = contrast(page, [3]int{topChannel, topChannel, topChannel}) >= contrast(page, [3]int{})

	if l.neutral.C <= tintedFrom {
		l.neutral = oklch{C: neutralTint, H: l.accent.H}
	}

	return l
}

// solve moves the lightness of a colour toward the text until it has the contrast with every background, or to the
// extreme when it cannot.
func (l layer) solve(c oklch, target float64, backs ...[3]int) [3]int {
	const steps = 16

	target *= margin

	passes := func(light float64) ([3]int, bool) {
		c.L = light
		rgb := c.rgb()

		for _, back := range backs {
			if contrast(rgb, back) < target || (luminance(rgb) > luminance(back)) != l.dark {
				return rgb, false
			}
		}

		return rgb, true
	}

	near, far := 0.0, 1.0
	if !l.dark {
		near, far = 1, 0
	}

	best, _ := passes(far)

	for range steps {
		middle := (near + far) / 2 //nolint:mnd // bisection
		if rgb, ok := passes(middle); ok {
			best, far = rgb, middle
		} else {
			near = middle
		}
	}

	return best
}

// keep is the colour as it is when it has the contrast already, else [layer.solve]'s.
func (l layer) keep(rgb [3]int, target float64, backs ...[3]int) [3]int {
	for _, back := range backs {
		if contrast(rgb, back) < target {
			return l.solve(toOKLCH(rgb), target, backs...)
		}
	}

	return rgb
}

// palette is every token of the layer.
func (l layer) palette() Palette {
	p := Palette{}
	set := func(token Token, rgb [3]int) [3]int {
		p[token] = hexOfRGB(rgb)

		return rgb
	}
	fill := func(token Token, target float64) [3]int { return set(token, l.solve(l.neutral, target, l.back)) }

	set(Base, l.back)
	surface := fill(Surface, l.want.surface)
	fill(Hover, l.want.hover)
	fill(Overlay, l.want.overlay)
	fill(Border, l.want.border)
	fill(BorderStrong, l.want.borderStrong)

	// Text is solved on the surface, which is harder than the background itself, so it reads on both.
	set(Text, l.solve(l.neutral, l.want.text, surface))
	set(TextMuted, l.solve(l.neutral, l.want.muted, surface))
	set(TextSubtle, l.solve(l.neutral, l.want.subtle, surface))
	set(TextDisabled, l.solve(l.neutral, l.want.disabled, surface))

	accent, on := l.accentFill()
	set(Accent, accent)
	set(OnAccent, on)
	set(AccentText, l.keep(l.accent.rgb(), l.want.accentText, surface))
	set(Selected, l.solve(oklch{C: min(l.accent.C, bandChroma), H: l.accent.H}, l.want.selected, l.back))

	l.statuses(set, surface)
	l.data(set, surface)

	return p
}

// accentFill is the accent and the text on it. The accent stays as it is when it stands out and one of the two texts
// reads on it; else its lightness moves as little as that takes.
//
//nolint:gocognit,mnd // two ways and two texts; near white and near black
func (l layer) accentFill() (fill, on [3]int) {
	light := oklch{L: 0.985, C: 0.005, H: l.accent.H}.rgb()
	dark := oklch{L: 0.16, C: 0.01, H: l.accent.H}.rgb()

	const (
		steps = 100
		reads = 4.5
	)

	for i := range steps {
		for _, way := range [2]float64{1, -1} {
			c := l.accent
			c.L += way * float64(i) / steps

			if c.L < 0 || c.L > 1 {
				continue
			}

			fill = c.rgb()
			if contrast(fill, l.back) < l.want.accent {
				continue
			}

			if contrast(fill, dark) >= reads {
				return fill, dark
			}

			if contrast(fill, light) >= reads {
				return fill, light
			}
		}
	}

	return l.solve(l.accent, l.want.accent, l.back), light
}

// statuses sets the status colours and their bands.
func (l layer) statuses(set func(Token, [3]int) [3]int, surface [3]int) {
	const (
		leastChroma, mostChroma = 0.09, 0.15
		onDark, onLight         = 0.76, 0.52
	)

	lightness := onDark
	if !l.dark {
		lightness = onLight
	}

	for _, s := range [...]struct {
		text, band Token
		hue        float64
	}{
		{Success, SuccessBg, hueSuccess},
		{Warning, WarningBg, hueWarning},
		{Danger, DangerBg, hueDanger},
		{Info, InfoBg, hueInfo},
	} {
		band := set(s.band, l.solve(oklch{C: bandChroma, H: s.hue}, l.want.statusBand, l.back))
		text := oklch{L: lightness, C: min(max(l.accent.C, leastChroma), mostChroma), H: s.hue}
		set(s.text, l.keep(text.rgb(), l.want.status, band, surface))
	}
}

// data sets the colours of code and of charts.
func (l layer) data(set func(Token, [3]int) [3]int, surface [3]int) {
	for _, s := range [...]struct {
		token Token
		hue   float64
	}{
		{SyntaxKeyword, 300},
		{SyntaxFunction, hueInfo},
		{SyntaxType, 195},
		{SyntaxString, hueSuccess},
		{SyntaxNumber, hueWarning},
	} {
		set(s.token, l.solve(oklch{C: codeChroma, H: s.hue}, l.want.status, surface))
	}

	for i, token := range Series() {
		hue := math.Mod(l.accent.H+float64(i*dataStep), 360) //nolint:mnd // a full turn
		set(token, l.solve(oklch{C: dataChroma, H: hue}, l.want.accent, l.back))
	}
}
