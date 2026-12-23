// Package style maps Crush's colour tokens onto the active PiG theme and renders Markdown in them.
package style

import (
	"strings"

	"github.com/8-six/piglin/frontend/format"
)

// Percent thresholds at which a limit turns to the warning and the error colour; Crush flags context use above 80.
const (
	WarnPercent = 80
	HotPercent  = 95
)

// LimitToken is the colour of a limit that is percent used: Accent below 80%, Warning from 80%, Error from 95%.
func LimitToken(percent float64) Token {
	switch {
	case percent >= HotPercent:
		return Error
	case percent >= WarnPercent:
		return Warning
	default:
		return Accent
	}
}

// Bar is width cells filled to percent in the token's colour over a dim track.
func Bar(p Palette, percent float64, width int, token Token) string {
	filled := min(width, max(0, int(percent/percentOf*float64(width)+rounding)))

	return p.Fg(token, strings.Repeat(BarFill, filled)) + p.Track(strings.Repeat(BarTrack, width-filled))
}

const (
	percentOf = 100
	rounding  = 0.5
)

// Compact writes a token count with format.Tokens: 950, 12.3k, 1.2M.
func Compact(n int) string { return format.Tokens(n) }

// Short writes a token count with format.Tokens: 842, 1.1k, 127.1k, 272k, 1.2M.
func Short(n int) string { return format.Tokens(n) }

// Percent writes a percentage with format.Percent: 47%, and <1% for a positive share under one.
func Percent(p float64) string { return format.Percent(p) }

// ruleWidth is the cells of a horizontal rule; indent the cells of list nesting and code block margin.
const (
	ruleWidth = 8
	indent    = 2
	codePad   = " " // the cell inline code keeps inside its background on each side
)

// PiCursor marks the selected row in the lists that PiG draws itself.
const PiCursor = "→"

// Glyphs of the frontend's typography, the same in every icon set. What a set changes is in pig-kit/icon.
const (
	FocusMarker    = "›"
	PreviousMarker = "‹"

	Times = "×" // the multiplication sign in the cost report
	Arrow = "→"

	SectionSeparator = "─"
	Bullet           = "•"
	DetailSeparator  = "·"

	BorderThin       = "│"
	RoundTopLeft     = "╭"
	RoundTopRight    = "╮"
	RoundBottomLeft  = "╰"
	RoundBottomRight = "╯"

	ScrollbarThumb = "┃"
	ScrollbarTrack = "│"

	Ellipsis = "…"
	Minus    = "−"
	EmDash   = "—"

	ArrowUp   = "↑"
	ArrowDown = "↓"
	ArrowLeft = "←"

	// Cell is the one glyph of the Context map and its legend; without colours each category has its own.
	Cell = "█"

	// BarTrack is the glyph of the empty part of a bar and of a sparkline's padding.
	BarTrack = "░"

	// BarFill is the glyph of the filled part of a bar.
	BarFill = "█"

	// SparkLevels are the eight heights of a sparkline cell, lowest first.
	SparkLevels = "▁▂▃▄▅▆▇█"

	// SpinnerBars, SpinnerDots and SpinnerPulse are the frame sets of the working indicator's presets.
	SpinnerBars  = "▁▂▃▄▅▆▇"
	SpinnerDots  = "⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏"
	SpinnerPulse = "⠋⠉⠙⠚⠒⠂⠂⠒⠲⠴⠤⠄⠄⠤⠠⠠⠤⠦⠖⠒⠐⠐⠒⠓⠋"

	// CylonHead is the bright cell of the working indicator's scanner.
	CylonHead = "█"

	// FrameTopLeft and the other Frame glyphs draw the rounded border of an overlay.
	FrameTopLeft     = "╭"
	FrameTopRight    = "╮"
	FrameBottomLeft  = "╰"
	FrameBottomRight = "╯"
	FrameHorizontal  = "─"
	FrameVertical    = "│"
)
