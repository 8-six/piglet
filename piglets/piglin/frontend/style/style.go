// Package style computes the colours of the screen, has its glyphs, and renders Markdown in them.
package style

import (
	"strings"

	"github.com/8-six/piglin/frontend/format"
)

// The percentages above which a limit warns, and above which it is nearly used up.
const (
	WarnPercent = 70
	HotPercent  = 90
)

// LimitToken is the colour of the bar of a limit that is percent used.
func LimitToken(percent float64) Token {
	switch {
	case percent > HotPercent:
		return Danger
	case percent > WarnPercent:
		return Warning
	default:
		return Accent
	}
}

// LimitText is the colour of the number of a limit, which stands out only once it matters.
func LimitText(percent float64) Token {
	if percent > WarnPercent {
		return LimitToken(percent)
	}

	return TextMuted
}

// Bar is width cells filled to percent in the token's colour, to an eighth of a cell, over a track.
func Bar(p Palette, percent float64, width int, token Token) string {
	return BarOver(p, percent, width, token, Border)
}

// BarOver is [Bar] with the track in another colour, for a fill that the border colour does not stand out from.
func BarOver(p Palette, percent float64, width int, token, track Token) string {
	const (
		whole  = 100
		eighth = 8
		half   = 0.5
	)

	parts := []rune(" ▏▎▍▌▋▊▉")
	eighths := min(max(int(percent/whole*float64(width*eighth)+half), 0), width*eighth)

	fill := strings.Repeat(Cell, eighths/eighth)
	if rest := eighths % eighth; rest > 0 {
		fill += string(parts[rest])
	}

	return p.Fg(token, fill) + p.Fg(track, strings.Repeat(SectionSeparator, width-(eighths+eighth-1)/eighth))
}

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
	TabUnderline     = "━"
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

	// EmptyCell is the glyph of the Context map's free space.
	EmptyCell = "░"

	// SparkLevels are the eight heights of a sparkline cell, lowest first.
	SparkLevels = "▁▂▃▄▅▆▇█"

	// SpinnerBars and SpinnerPulse are the frame sets of the working indicator's presets.
	SpinnerBars  = "▁▂▃▄▅▆▇"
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
