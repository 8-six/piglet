// Package working draws the animated indicator shown while PiG works: a few presets, one frame per tick, painted in
// theme tokens.
package working

import (
	"slices"
	"strings"
	"time"

	"github.com/8-six/truffle/frontend/style"
)

// Interval is the time between frames.
const Interval = 100 * time.Millisecond

// Names of the presets. Default is the one an unknown or empty setting means.
const (
	Shimmer = "shimmer"
	Waves   = "waves"
	DNA     = "dna"
	Cylon   = "cylon"
	Snake   = "snake"
	Dots    = "dots"
	Pulse   = "pulse"
	None    = "none"

	Default      = Shimmer
	DefaultLabel = "Working"
)

//nolint:gochecknoglobals // the preset list, in the order the settings picker steps through it
var presets = []string{Shimmer, Waves, DNA, Cylon, Snake, Dots, Pulse, None}

// Presets lists the preset names.
func Presets() []string { return append([]string(nil), presets...) }

// Normalize is the preset a setting names; an empty or unknown name is the default.
func Normalize(name string) string {
	if slices.Contains(presets, name) {
		return name
	}

	return Default
}

// Animated reports whether the preset changes from frame to frame, which is when a ticker has to run.
func Animated(name string) bool { return Normalize(name) != None }

// Frame is the indicator row for a preset, a label and the frame counter tick.
func Frame(p style.Palette, preset, label string, tick int) string {
	if label == "" {
		label = DefaultLabel
	}

	switch Normalize(preset) {
	case Shimmer:
		return shimmer(p, label, tick)
	case Waves:
		return withLabel(p, waves(p, tick), label)
	case DNA:
		return withLabel(p, helix(p, tick), label)
	case Cylon:
		return withLabel(p, cylon(p, tick), label)
	case Snake:
		return withLabel(p, snake(p, tick), label)
	case Dots:
		return withLabel(p, p.Fg(style.Primary, string(dotFrames[tick%len(dotFrames)])), label)
	case Pulse:
		return pulse(p, label, tick)
	default:
		return p.Fg(style.FgMoreSubtle, label)
	}
}

func withLabel(p style.Palette, indicator, label string) string {
	return indicator + " " + p.Fg(style.FgSubtle, label)
}

// ramp is the share, in percent, of cell i of n along the primary to secondary gradient.
func ramp(i, n int) int {
	if n <= 1 {
		return 0
	}

	return i * 100 / (n - 1)
}

// bounce folds a counter into a back-and-forth walk over 0..span.
func bounce(tick, span int) int {
	if span <= 0 {
		return 0
	}

	round := span + span
	at := tick % round

	if at > span {
		return round - at
	}

	return at
}

const (
	shimmerReach = 2 // cells the sweep starts and ends outside the word
	shimmerPause = 6 // frames the label rests between sweeps
	glowShare    = 50
)

func distance(a, b int) int { return max(a-b, b-a) }

// shimmer sweeps a bright, bold window over the label's gradient; the sweep starts and ends outside the word, so the
// label rests for a moment.
func shimmer(p style.Palette, label string, tick int) string {
	cells := []rune(label)
	at := tick%(len(cells)+2*shimmerReach+shimmerPause) - shimmerReach

	var out strings.Builder

	for i, cell := range cells {
		text := string(cell)

		switch distance(i, at) {
		case 0:
			text = p.Bold(style.FgBase, text)
		case 1:
			text = style.Strong(p.Mix(style.Primary, style.FgBase, glowShare, text))
		default:
			text = p.Mix(style.Primary, style.Secondary, ramp(i, len(cells)), text)
		}

		_, _ = out.WriteString(text) // writes to a [strings.Builder] cannot fail
	}

	return out.String()
}

//nolint:gochecknoglobals // the glyph sets of the presets
var (
	barLevels = []rune(style.SpinnerBars)
	dotFrames = []rune(style.SpinnerDots)
	dnaFrames = []rune(style.SpinnerPulse)
)

const indicatorCells = 7

// waves is little bars rising and falling, each a step behind its neighbour.
func waves(p style.Palette, tick int) string {
	var out strings.Builder

	for i := range indicatorCells {
		level := bounce(tick+i, len(barLevels)-1)
		// Writes to a [strings.Builder] cannot fail.
		_, _ = out.WriteString(p.Mix(style.Primary, style.Secondary, ramp(i, indicatorCells), string(barLevels[level])))
	}

	return out.String()
}

// helix is braille strands scrolling by, each cell two frames ahead of the one before it.
func helix(p style.Palette, tick int) string {
	var out strings.Builder

	for i := range indicatorCells {
		frame := dnaFrames[(tick+i*2)%len(dnaFrames)]
		_, _ = out.WriteString(p.Mix(style.Primary, style.Secondary, ramp(i, indicatorCells), string(frame)))
	}

	return out.String()
}

const cylonCells = 8

// cylon is a bright block scanning back and forth between brackets, with a dimmer trail either side.
func cylon(p style.Palette, tick int) string {
	head := bounce(tick, cylonCells-1)

	var out strings.Builder

	for i := range cylonCells {
		switch distance(i, head) {
		case 0:
			_, _ = out.WriteString(p.Fg(style.Primary, style.CylonHead)) // writes to a [strings.Builder] cannot fail
		case 1:
			_, _ = out.WriteString(p.Fg(style.Secondary, "=")) // writes to a [strings.Builder] cannot fail
		default:
			_, _ = out.WriteString(" ") // writes to a [strings.Builder] cannot fail
		}
	}

	return p.Fg(style.FgMoreSubtle, "[") + out.String() + p.Fg(style.FgMoreSubtle, "]")
}

const (
	snakeBody  = "~*'*~@>"
	snakeTrack = 14
)

// snake crawls along a track and wraps around its end.
func snake(p style.Palette, tick int) string {
	track := []rune(strings.Repeat(" ", snakeTrack))

	for i, cell := range []rune(snakeBody) {
		track[(tick+i)%snakeTrack] = cell
	}

	return p.Gradient(style.Primary, style.Secondary, string(track))
}

const pulseHalf = 10 // frames from the muted to the accent colour

// pulse fades the label, and a dot before it, between a muted and the accent colour; without colours it alternates bold
// and plain.
func pulse(p style.Palette, label string, tick int) string {
	at := bounce(tick, pulseHalf)
	text := style.StatusDot + " " + label

	if _, ok := p[style.Primary]; !ok {
		if at > pulseHalf/2 {
			return style.Strong(text)
		}

		return text
	}

	return p.Mix(style.FgMoreSubtle, style.Primary, at*100/pulseHalf, text)
}

// Spinner is the glyph of a running tool call: a block bar rising and falling with the tick, in the gradient of the
// indicator's colours. It uses the block elements, which every monospace font draws, and not braille, which many
// draw as an empty box. The still preset keeps a static dot.
func Spinner(p style.Palette, preset string, tick int) string {
	if !Animated(preset) {
		return p.Fg(style.Primary, style.StatusDot)
	}

	span := len(barLevels) - 1
	at := bounce(tick, span)

	return p.Mix(style.Primary, style.Secondary, at*100/span, string(barLevels[at]))
}
