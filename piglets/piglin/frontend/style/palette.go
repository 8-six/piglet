package style

import (
	"fmt"
	"maps"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"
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

// Bg paints the background; unchanged when the theme has none.
func (p Palette) Bg(token Token, s string) string {
	rgb, ok := p.rgb(token)
	if !ok || s == "" {
		return s
	}

	return fmt.Sprintf("\x1b[48;2;%d;%d;%dm%s\x1b[49m", rgb[0], rgb[1], rgb[2], s)
}

// Fill paints text on a background, or reverse video without one.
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

// Struck is s with a line through it, for finished items; the one place the strike escape is written.
func Struck(s string) string {
	return "\x1b[9m" + s + "\x1b[29m"
}

// Gradient ramps from one token to another, cell by cell.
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

// FgHover is Fg shifted toward fgBase, for hover.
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

func lerp(from, to int, t float64) int {
	return from + int(math.Round(float64(to-from)*t))
}

// hoverShare is the hover shift in percent.
const hoverShare = 35

const percent = 100

// Mix blends share percent from one token to another.
func (p Palette) Mix(from, to Token, share int, s string) string {
	a, okA := p.rgb(from)
	b, okB := p.rgb(to)

	if !okA || !okB || s == "" {
		return p.Fg(from, s)
	}

	t := float64(min(max(share, 0), percent)) / percent

	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm%s\x1b[39m", lerp(a[0], b[0], t), lerp(a[1], b[1], t), lerp(a[2], b[2], t), s)
}

// Recede moves the colors toward the background, or dims without colors.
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

		from, ok := parseHex(hex)
		if !ok {
			continue
		}

		t := float64(share) / percent

		out[token] = fmt.Sprintf("#%02x%02x%02x", lerp(from[0], bg[0], t), lerp(from[1], bg[1], t), lerp(from[2], bg[2], t))
	}

	return out
}

// dimKey marks a palette that has no colours to mix: its text tokens paint as dim (SGR 2) instead.
const dimKey Token = "~dim"

// recedeShare is how far Recede moves each token.
//
//nolint:gochecknoglobals,mnd // the table of shares
var recedeShare = map[Token]int{
	FgBase: 30, FgSubtle: 55, FgMoreSubtle: 62, FgMostSubtle: 70, Separator: 55, Primary: 50, Secondary: 50,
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

// Track paints the unfilled part of a bar: the separator colour, or dim where the theme has none.
func (p Palette) Track(s string) string {
	if _, ok := p.rgb(Separator); ok || s == "" {
		return p.Fg(Separator, s)
	}

	return "\x1b[2m" + s + "\x1b[22m"
}

// Color returns the token's "#rrggbb", or "" for the terminal's own colour.
func (p Palette) Color(token Token) string {
	return p[token]
}

// parseHex reads "#rrggbb". It runs for every painted text, so it does without [fmt.Sscanf].
func parseHex(hex string) (rgb [3]int, ok bool) {
	const digits = len("#rrggbb")

	if len(hex) < digits || hex[0] != '#' {
		return rgb, false
	}

	n, err := strconv.ParseUint(hex[1:digits], 16, 32)
	if err != nil {
		return rgb, false
	}

	return [3]int{int(n >> 16), int(n >> 8 & 0xff), int(n & 0xff)}, true //nolint:mnd // a byte per channel
}

// roles is the one place Crush tokens meet PiG theme tokens.
var roles = map[Token]string{ //nolint:gochecknoglobals // the one token table
	Text: "text", TextMuted: "muted", TextSubtle: "dim", FgMostSubtle: "dim", Accent: "accent",
	Info: "mdLink", Success: "success", Warning: "warning", Error: "error",
	Border: "border", BorderFocus: "borderAccent", Surface: "cardBg",
	SelBg: "selectedBg", SelFg: "text", Chip: "accent",
	OnPrimary: "pageBg", BgBase: "pageBg", BgLessVisible: "toolPendingBg", Separator: "borderMuted",
	BashMode:          "bashMode",
	SuccessMoreSubtle: "toolDiffAdded", SuccessMostSubtle: "toolSuccessBg",
	DestructiveSubtle: "toolErrorBg", WarningSubtle: "searchMatchBg",
	InfoMoreSubtle: "thinkingLow", InfoMostSubtle: "infoBg",
	DiffAdded: "toolDiffAdded", DiffRemoved: "toolDiffRemoved", DiffContext: "toolDiffContext",
	ToolPendingBg: "toolPendingBg", ToolSuccessBg: "toolSuccessBg", ToolErrorBg: "toolErrorBg",
	ToolTitle: "toolTitle", ToolOutput: "toolOutput", MdLink: "mdLink", MdLinkURL: "mdLinkUrl",
	MdCode: "mdCode", MdCodeBlock: "mdCodeBlock", MdCodeBlockBorder: "mdCodeBlockBorder", MdQuote: "mdQuote",
	MdQuoteBorder: "mdQuoteBorder", MdHr: "mdHr", MdListBullet: "mdListBullet",
}

// Palette holds each Crush token as "#rrggbb". A token the theme leaves at the terminal's colour is absent.
type Palette map[Token]string

// Resolve builds the palette of a theme; a nil theme gives an empty palette.
func Resolve(theme *fe.Theme) Palette {
	if theme == nil {
		return Palette{}
	}

	return NewStyles(theme).Palette
}

// bandOff ends a background.
const bandOff = "\x1b[49m"

// Reband is a row an extension painted with the theme's band for the focused row in the band of our own lists.
func (p Palette) Reband(row string) string {
	rgb, ok := p.rgb(themeSelBg)
	if !ok {
		return p.reverseFocus(row)
	}

	before, rest, found := strings.Cut(row, fmt.Sprintf("\x1b[48;2;%d;%d;%dm", rgb[0], rgb[1], rgb[2]))
	if !found {
		return row
	}

	band, after, _ := strings.Cut(rest, bandOff)

	return before + p.Fill(SelBg, SelFg, ansi.Strip(band)) + after
}

// anyBand starts a background colour.
var anyBand = regexp.MustCompile(`\x1b\[48;[\d;]+m`)

// reverseFocus is Reband without colours: the extension's band will not show, so a row whose band starts with the
// cursor is reversed.
func (p Palette) reverseFocus(row string) string {
	at := anyBand.FindStringIndex(row)
	if at == nil {
		return row
	}

	band, after, _ := strings.Cut(row[at[1]:], bandOff)

	text := ansi.Strip(band)
	if !strings.HasPrefix(text, icon.Cursor.Lead()) {
		return row
	}

	return row[:at[0]] + p.Fill(SelBg, SelFg, text) + after
}

func (p Palette) rgb(token Token) ([3]int, bool) { return parseHex(p.Color(token)) }

// selectionShare is how much of the accent, in percent, the band of the focused row has over the page.
const selectionShare = 22

// tintSelection makes the focused row's band the accent over the page, so that it belongs to the accent of any theme.
func (p Palette) tintSelection() {
	page, okPage := p.rgb(BgBase)
	accent, okAccent := p.rgb(Accent)

	if !okPage || !okAccent {
		return
	}

	if own, ok := p[SelBg]; ok {
		p[themeSelBg] = own
	}

	const t = float64(selectionShare) / percent

	p[SelBg] = fmt.Sprintf("#%02x%02x%02x",
		lerp(page[0], accent[0], t), lerp(page[1], accent[1], t), lerp(page[2], accent[2], t))
}

// quiet blends subtle text share percent from the background.
func (p Palette) quiet(share int, s string) string {
	if _, ok := p.rgb(BgBase); !ok {
		return "\x1b[2m" + s + "\x1b[22m"
	}

	return p.Mix(BgBase, FgSubtle, share, s)
}
