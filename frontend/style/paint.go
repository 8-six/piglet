package style

import (
	"fmt"
	"math"
	"strings"
)

// Fg paints s in the token's colour; a token the theme leaves at the terminal's colour returns s unchanged.
func (p Palette) Fg(token Token, s string) string {
	rgb, ok := p.rgb(token)
	if !ok || s == "" {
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
	return "\x1b[1m" + p.Fg(token, s) + "\x1b[22m"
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
			_, _ = out.WriteRune(cell)

			continue
		}

		t := 0.0
		if len(cells) > 1 {
			t = float64(i) / float64(len(cells)-1)
		}

		fmt.Fprintf(&out, "\x1b[38;2;%d;%d;%dm%c", lerp(a[0], b[0], t), lerp(a[1], b[1], t), lerp(a[2], b[2], t), cell)
	}

	_, _ = out.WriteString("\x1b[39m")

	return out.String()
}

func lerp(from, to int, t float64) int {
	return from + int(math.Round(float64(to-from)*t))
}

// hoverShare is how far, in percent, a hovered token moves toward fgBase: enough to notice, not enough to read as
// another colour.
const hoverShare = 35

const percent = 100

// FgHover is Fg with the token's colour shifted toward fgBase (toward primary for fgBase itself), how a clickable
// thing looks under the pointer. A colour left at the terminal's paints as Fg does.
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
