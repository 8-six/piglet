// Package style maps Crush's colour tokens onto the active PiG theme and renders Markdown in them.
package style

import (
	"strings"

	"github.com/8-six/truffle/frontend/format"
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

// ListCursor marks the selected row of a list, Pi's "→".
const ListCursor = "→"

// Glyphs Crush draws with: the single-purpose marker runes of the frontend, each named for the kind of thing it marks.
const (
	FocusMarker    = "›"
	PreviousMarker = "‹"
	GitBehind      = "⇣"
	GitAhead       = "⇡"
	StatusDot      = "●" // a status, coloured by it, and the separator of the quota windows
	ToolError      = StatusFailedGlyph

	Times   = "×" // the multiplication sign in the cost report
	Check   = StatusSuccessGlyph
	StarOn  = "★"
	StarOff = "☆"
	Spinner = "⋯"
	Arrow   = "→"

	SectionSeparator = "─"
	Bullet           = "•"
	DetailSeparator  = "·"

	BorderThin       = "│"
	RoundTopLeft     = "╭"
	RoundTopRight    = "╮"
	RoundBottomLeft  = "╰"
	RoundBottomRight = "╯"
	DisclosureClosed = "▸"
	DisclosureOpen   = "▾"

	ScrollbarThumb = "┃"
	ScrollbarTrack = "│"

	RadioOn  = StatusCurrentGlyph
	RadioOff = StatusPendingGlyph

	SkillIcon   = "▲"
	Ellipsis    = "…"
	WarningIcon = StatusWarningGlyph
	ErrorIcon   = StatusFailedGlyph // before an LSP's error count, as WarningIcon before its warning count
	ImageIcon   = "▣"
	TextIcon    = "≡"
	Minus       = "−"
	EmDash      = "—"
	SwatchCell  = "■"

	ArrowUp   = "↑"
	ArrowDown = "↓"
	ArrowLeft = "←"

	// Cell is the one glyph of the Context map and its legend; categories differ by colour only.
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
