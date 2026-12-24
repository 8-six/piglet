package style

import (
	"strconv"
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/charmbracelet/x/ansi"
)

// Palette holds the colour of each token on one background as "#rrggbb". A token without one paints with the terminal's
// own colour, or faint.
type Palette map[Token]string

// Color returns the token's "#rrggbb", or "" for the terminal's own colour.
func (p Palette) Color(token Token) string {
	if p[token] == faint {
		return ""
	}

	return p[token]
}

// Fg paints s in the token's colour.
func (p Palette) Fg(token Token, s string) string {
	if s == "" {
		return s
	}

	rgb, ok := p.rgb(token)
	if ok {
		return colored(false, rgb, s, "\x1b[39m")
	}

	if p[token] == faint {
		return "\x1b[2m" + s + "\x1b[22m"
	}

	return s
}

// Bg paints the background; unchanged when the theme paints none.
func (p Palette) Bg(token Token, s string) string {
	rgb, ok := p.rgb(token)
	if !ok || s == "" {
		return s
	}

	return colored(true, rgb, s, bandOff)
}

// Fill paints text on a background, or reverse video in a theme that paints none.
func (p Palette) Fill(background, text Token, s string) string {
	_, paints := p.rgb(background)
	_, reads := p.rgb(text)

	switch {
	case s == "":
		return s
	case paints && reads:
		return p.Bg(background, p.Fg(text, s))
	default:
		return Reverse(s)
	}
}

// Bold is Fg in bold.
func (p Palette) Bold(token Token, s string) string { return Strong(p.Fg(token, s)) }

// Hovered is Fg under the pointer: on the hover band, or bold in a theme that paints none.
func (p Palette) Hovered(token Token, s string) string {
	if _, ok := p.rgb(Hover); !ok {
		return p.Bold(token, s)
	}

	return p.Bg(Hover, p.Fg(token, s))
}

// Mix blends share percent from one token to another.
func (p Palette) Mix(from, to Token, share int, s string) string {
	a, okA := p.rgb(from)
	b, okB := p.rgb(to)

	if !okA || !okB || s == "" {
		return p.Fg(from, s)
	}

	share = min(max(share, 0), percent)
	for i := range a {
		a[i] += (b[i] - a[i]) * share / percent
	}

	return colored(false, a, s, "\x1b[39m")
}

const percent = 100

// Strong is s in bold, whatever colours it already carries; the one place the bold escape is written.
func Strong(s string) string { return "\x1b[1m" + s + "\x1b[22m" }

// Struck is s with a line through it, for finished items; the one place the strike escape is written.
func Struck(s string) string { return "\x1b[9m" + s + "\x1b[29m" }

// Reverse paints s in reverse video, the cursor and no-colour fallback.
func Reverse(s string) string { return "\x1b[7m" + s + "\x1b[27m" }

// Underline paints s underlined; the only place the underline escape is written.
func Underline(s string) string { return "\x1b[4m" + s + "\x1b[24m" }

// Reset ends any active text style; the only place the reset escape is written outside [Palette].
const Reset = "\x1b[0m"

// colored is s between a colour and the sequence that ends it. It runs for every painted text, so it does without
// [fmt.Sprintf].
func colored(background bool, rgb [3]int, s, end string) string {
	const longest = len("\x1b[38;2;255;255;255m")

	out := make([]byte, 0, longest+len(s)+len(end))
	out = append(appendColor(out, background, rgb), s...)

	return string(append(out, end...))
}

func appendColor(out []byte, background bool, rgb [3]int) []byte { //nolint:revive // as above
	start := "\x1b[38;2"
	if background {
		start = "\x1b[48;2"
	}

	out = append(out, start...)
	for _, v := range rgb {
		out = strconv.AppendInt(append(out, ';'), int64(v), 10) //nolint:mnd // decimal
	}

	return append(out, 'm')
}

// parseHex reads "#rrggbb". It runs for every painted text, so it does without [fmt.Sscanf].
func parseHex(hex string) (rgb [3]int, ok bool) {
	const digits = len("#rrggbb")

	if len(hex) != digits || !strings.HasPrefix(hex, "#") {
		return rgb, false
	}

	n, err := strconv.ParseUint(hex[1:], 16, 32)
	if err != nil {
		return rgb, false
	}

	return [3]int{int(n >> 16), int(n >> 8 & 0xff), int(n & 0xff)}, true //nolint:mnd // a byte per channel
}

// Focus is the row the keys act on: the focus bar, then plain text in bold on the selection, padded to width.
func (p Palette) Focus(text string, width int) string { return p.FocusRow(p.Bold(Text, text), width) }

// FocusRow is Focus with text that is painted already. A theme that paints no selection reverses it.
func (p Palette) FocusRow(painted string, width int) string {
	bar := p.Fg(Accent, icon.Cursor.String())

	if _, ok := p.rgb(Selected); !ok {
		room := max(0, width-ansi.StringWidth(bar))
		plain := ansi.Truncate(ansi.Strip(painted), room, Ellipsis)

		return bar + Reverse(plain+strings.Repeat(" ", max(0, room-ansi.StringWidth(plain))))
	}

	return p.Panel(Selected, bar+painted, width)
}

// HoverRow is a row under the pointer, padded to width.
func (p Palette) HoverRow(row string, width int) string {
	if _, ok := p.rgb(Hover); !ok {
		return Strong(row)
	}

	return p.Panel(Hover, row, width)
}

func (p Palette) rgb(token Token) ([3]int, bool) { return parseHex(p[token]) }
