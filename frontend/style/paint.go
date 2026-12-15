package style

import (
	"fmt"
	"maps"
	"math"
	"strings"
)

// Fg paints s in the token's colour; a token the theme leaves at the terminal's colour returns s unchanged.
func (p Palette) Fg(token Token, s string) string {
	rgb, ok := p.rgb(token)

	if s == "" {
		return s
	}

	if !ok {
		if _, dimmed := p[dimKey]; dimmed && recedes(token) {
			return "\x1b[2m" + s + "\x1b[22m"
		}

		return s
	}

	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm%s\x1b[39m", rgb[0], rgb[1], rgb[2], s)
}

// Bg paints the background of s in the token's colour; a token the theme leaves at the terminal's colour returns s
// unchanged.
func (p Palette) Bg(token Token, s string) string {
	rgb, ok := p.rgb(token)
	if !ok || s == "" {
		return s
	}

	return fmt.Sprintf("\x1b[48;2;%d;%d;%dm%s\x1b[49m", rgb[0], rgb[1], rgb[2], s)
}

// Fill paints s as text on a background token; a theme that leaves the background at the terminal's colour (the system
// theme) gets reverse video instead, so the fill never vanishes.
func (p Palette) Fill(background, text Token, s string) string {
	if _, ok := p.rgb(background); !ok {
		if s == "" {
			return s
		}

		return "\x1b[7m" + s + "\x1b[27m"
	}

	return p.Bg(background, p.Fg(text, s))
}

// Bold is Fg in bold.
func (p Palette) Bold(token Token, s string) string {
	return Strong(p.Fg(token, s))
}

// Strong is s in bold, whatever colours it already carries; the one place the bold escape is written.
func Strong(s string) string {
	return "\x1b[1m" + s + "\x1b[22m"
}

func (p Palette) rgb(token Token) ([3]int, bool) {
	var rgb [3]int

	hex := p.Color(token)
	if hex == "" {
		return rgb, false
	}

	_, err := fmt.Sscanf(hex, "#%02x%02x%02x", &rgb[0], &rgb[1], &rgb[2])

	return rgb, err == nil
}

// Gradient paints s with a colour ramp from one token to another, one cell at a time; without both colours it falls
// back to the first token's plain paint.
func (p Palette) Gradient(from, to Token, s string) string {
	a, okA := p.rgb(from)
	b, okB := p.rgb(to)
	cells := []rune(s)

	if !okA || !okB || len(cells) == 0 {
		return p.Fg(from, s)
	}

	var out strings.Builder

	for i, cell := range cells {
		if cell == ' ' {
			_, _ = out.WriteRune(cell) // writes to a [strings.Builder] cannot fail

			continue
		}

		t := 0.0
		if len(cells) > 1 {
			t = float64(i) / float64(len(cells)-1)
		}

		fmt.Fprintf(&out, "\x1b[38;2;%d;%d;%dm%c", lerp(a[0], b[0], t), lerp(a[1], b[1], t), lerp(a[2], b[2], t), cell)
	}

	_, _ = out.WriteString("\x1b[39m") // writes to a [strings.Builder] cannot fail

	return out.String()
}

func lerp(from, to int, t float64) int {
	return from + int(math.Round(float64(to-from)*t))
}

// hoverShare is how far, in percent, a hovered token moves toward fgBase: enough to notice, not enough to read as
// another colour.
const hoverShare = 35

const percent = 100

// FgHover is Fg with the token's colour shifted toward fgBase (toward primary for fgBase itself), how a clickable thing
// looks under the pointer. A colour left at the terminal's paints as Fg does.
func (p Palette) FgHover(token Token, s string) string {
	target := FgBase
	if token == FgBase {
		target = Primary
	}

	from, okFrom := p.rgb(token)
	to, okTo := p.rgb(target)

	if !okFrom || !okTo || s == "" {
		return p.Fg(token, s)
	}

	var shifted [3]int

	for i := range shifted {
		shifted[i] = from[i] + (to[i]-from[i])*hoverShare/percent
	}

	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm%s\x1b[39m", shifted[0], shifted[1], shifted[2], s)
}

// Mix paints s in the colour that is share percent of the way from one token to another; without both colours it paints
// as the first token does.
func (p Palette) Mix(from, to Token, share int, s string) string {
	a, okA := p.rgb(from)
	b, okB := p.rgb(to)

	if !okA || !okB || s == "" {
		return p.Fg(from, s)
	}

	t := float64(min(max(share, 0), percent)) / percent

	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm%s\x1b[39m", lerp(a[0], b[0], t), lerp(a[1], b[1], t), lerp(a[2], b[2], t), s)
}

// dimKey marks a palette that has no colours to mix: its text tokens paint as dim (SGR 2) instead.
const dimKey Token = "~dim"

// recedeShare is how far, in percent, Recede moves each token toward the background: labels and rules far, accents and
// the base text less.
//
//nolint:gochecknoglobals,mnd // the table of shares
var recedeShare = map[Token]int{
	FgBase: 30, FgSubtle: 55, FgMoreSubtle: 62, FgMostSubtle: 70, Separator: 55,
	Primary: 50, Secondary: 50,
	Success: 30, Warning: 25, Error: 20, Info: 35,
}

func recedes(token Token) bool {
	switch token { //nolint:exhaustive // only text tokens
	case FgBase, FgSubtle, FgMoreSubtle, FgMostSubtle, Separator, Primary, Secondary:
		return true
	default:
		return false
	}
}

// Recede is the palette with its colours moved toward bgBase, so what it paints sits close to the background; the
// palette of a theme with no colours (system) paints its text tokens dim instead.
func (p Palette) Recede() Palette {
	bg, ok := p.rgb(BgBase)
	out := make(Palette, len(p)+1)

	if !ok {
		maps.Copy(out, p)
		out[dimKey] = "1"

		return out
	}

	for token, hex := range p {
		out[token] = hex

		share, shifts := recedeShare[token]
		if !shifts {
			continue
		}

		var from [3]int

		_, err := fmt.Sscanf(hex, "#%02x%02x%02x", &from[0], &from[1], &from[2])
		if err != nil {
			continue
		}

		t := float64(share) / percent

		out[token] = fmt.Sprintf("#%02x%02x%02x", lerp(from[0], bg[0], t), lerp(from[1], bg[1], t), lerp(from[2], bg[2], t))
	}

	return out
}

// Track paints the unfilled part of a bar: the separator colour, or dim where the theme has none.
func (p Palette) Track(s string) string {
	if _, ok := p.rgb(Separator); ok || s == "" {
		return p.Fg(Separator, s)
	}

	return "\x1b[2m" + s + "\x1b[22m"
}

// Swatch is one "■" per colour, each in its own "#rrggbb" (a colour that does not parse is skipped), for showing
// another theme's palette; the colours come from data, not from the active theme.
func Swatch(hexes []string) string {
	var b strings.Builder

	for _, hex := range hexes {
		var r, g, bl int

		_, err := fmt.Sscanf(hex, "#%02x%02x%02x", &r, &g, &bl)
		if err != nil {
			continue
		}

		fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm"+SwatchCell+"\x1b[39m", r, g, bl)
	}

	return b.String()
}
