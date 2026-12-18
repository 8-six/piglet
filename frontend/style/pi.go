package style

// The Pi look, picked with TRUFFLE_STYLE=pi to compare with the shipped one: PiG's own message blocks, editor rules and
// glyphs in the theme's own roles. A prototype, not part of the shipped frontend.

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Pi reports whether the Pi look is on.
var Pi = os.Getenv("TRUFFLE_STYLE") == "pi" //nolint:gochecknoglobals // prototype switch

// Mix reports whether the mixed look is on, Truffle's default: its chat and composer with Pi's theme roles, rules and
// glyphs. TRUFFLE_STYLE=classic keeps the earlier look and TRUFFLE_STYLE=pi picks the Pi look.
var Mix = os.Getenv("TRUFFLE_STYLE") == "" || os.Getenv("TRUFFLE_STYLE") == "mix" //nolint:gochecknoglobals // a switch

// PiTouch reports whether Pi's rules and glyphs replace Truffle's in dialogs and lists: in the Pi look and the mix.
var PiTouch = Pi || Mix //nolint:gochecknoglobals // prototype switch

// The tool card designs of the mixed look, chosen with TRUFFLE_CARDS.
const (
	CardsPi   = "pi"   // Pi's own: a panel on the status background, padded above and below
	CardsZen  = "zen"  // one neutral panel for every card, the status in words, diffs with change bars
	CardsRail = "rail" // no panel: a rail in the status colour beside the card
)

// Cards is the tool card design of the mixed look, CardsRail unless TRUFFLE_CARDS names another.
var Cards = cardsFromEnv() //nolint:gochecknoglobals // prototype switch

func cardsFromEnv() string {
	switch v := os.Getenv("TRUFFLE_CARDS"); v {
	case CardsPi, CardsZen:
		return v
	default:
		return CardsRail
	}
}

var sgrSeq = regexp.MustCompile(`\x1b\[[0-9;:]*m`)

// keepBackground rewrites one SGR sequence so it never changes the background: a reset turns the block's background
// back on, and a background colour is dropped.
//
//nolint:cyclop // one branch per SGR parameter kind
func keepBackground(seq, on string) string {
	params := strings.Split(seq[2:len(seq)-1], ";")
	kept := make([]string, 0, len(params))
	reset := false

	for i := 0; i < len(params); i++ {
		switch p := params[i]; {
		case p == "" || p == "0":
			reset = true

			kept = append(kept, "0")
		case p == "49":
		case p == "48" && i+1 < len(params) && params[i+1] == "5":
			i += 2
		case p == "48" && i+1 < len(params) && params[i+1] == "2":
			i += 4
		case p == "38" && i+1 < len(params) && params[i+1] == "5":
			kept = append(kept, params[i:min(i+3, len(params))]...) //nolint:mnd // a fixed layout size
			i += 2
		case p == "38" && i+1 < len(params) && params[i+1] == "2":
			kept = append(kept, params[i:min(i+5, len(params))]...) //nolint:mnd // a fixed layout size
			i += 4
		default:
			kept = append(kept, p)
		}
	}

	out := ""
	if len(kept) > 0 {
		out = "\x1b[" + strings.Join(kept, ";") + "m"
	}

	if reset {
		out += on
	}

	return out
}

// Block paints rows width cells wide on the background token, with one cell of padding at each side and an empty row
// above and below, as Pi's Box(1, 1) draws user messages and tool results. Rows are cut to width-2 cells.
func (p Palette) Block(bg Token, rows []string, width int) []string {
	inner := max(1, width-2) //nolint:mnd // one cell each side
	on := ""

	if rgb, ok := p.rgb(bg); ok {
		on = fmt.Sprintf("\x1b[48;2;%d;%d;%dm", rgb[0], rgb[1], rgb[2])
	}

	paint := func(row string) string {
		row = ansi.Truncate(row, inner, "")
		fill := strings.Repeat(" ", max(0, inner-ansi.StringWidth(row)))

		if on == "" {
			return " " + row + fill + " "
		}

		row = sgrSeq.ReplaceAllStringFunc(row, func(seq string) string { return keepBackground(seq, on) })

		return on + " " + row + fill + " " + "\x1b[49m"
	}

	out := make([]string, 0, len(rows)+2) //nolint:mnd // the padding rows
	out = append(out, paint(""))

	for _, row := range rows {
		out = append(out, paint(row))
	}

	return append(out, paint(""))
}

// Rule is a full-width "─" line in the token's colour, as Pi draws above and below its editor.
func (p Palette) Rule(token Token, width int) string {
	return p.Fg(token, strings.Repeat(FrameHorizontal, max(0, width)))
}

// Tint paints a row on the background token out to width cells, keeping inner colours but not inner backgrounds.
func (p Palette) Tint(bg Token, row string, width int) string {
	row = ansi.Truncate(row, width, "")
	fill := strings.Repeat(" ", max(0, width-ansi.StringWidth(row)))

	rgb, ok := p.rgb(bg)
	if !ok {
		return row + fill
	}

	on := fmt.Sprintf("\x1b[48;2;%d;%d;%dm", rgb[0], rgb[1], rgb[2])
	row = sgrSeq.ReplaceAllStringFunc(row, func(seq string) string { return keepBackground(seq, on) })

	return on + row + fill + "\x1b[49m"
}

// Shade is the colour share percent of the way from BgBase to the token, the background the mixed look gives a block
// that the token's bar used to mark; ok is false when either colour is unknown.
func (p Palette) Shade(token Token, share int) (rgb [3]int, ok bool) {
	a, okA := p.rgb(BgBase)
	b, okB := p.rgb(token)

	if !okA || !okB {
		return rgb, false
	}

	t := float64(min(max(share, 0), percent)) / percent

	return [3]int{lerp(a[0], b[0], t), lerp(a[1], b[1], t), lerp(a[2], b[2], t)}, true
}

// TintToward paints a row out to width cells on the colour share percent of the way from BgBase to the token, keeping
// inner colours but not inner backgrounds; on a palette without colours the row is only padded.
func (p Palette) TintToward(token Token, share int, row string, width int) string {
	row = ansi.Truncate(row, width, "")
	fill := strings.Repeat(" ", max(0, width-ansi.StringWidth(row)))

	rgb, ok := p.Shade(token, share)
	if !ok {
		return row + fill
	}

	on := fmt.Sprintf("\x1b[48;2;%d;%d;%dm", rgb[0], rgb[1], rgb[2])
	row = sgrSeq.ReplaceAllStringFunc(row, func(seq string) string { return keepBackground(seq, on) })

	return on + row + fill + "\x1b[49m"
}

// Panel is row on the background token, filled to width cells: every background inside the row gives way to it, as in
// TintToward.
func (p Palette) Panel(token Token, row string, width int) string {
	row = ansi.Truncate(row, width, "")
	fill := strings.Repeat(" ", max(0, width-ansi.StringWidth(row)))

	rgb, ok := p.rgb(token)
	if !ok {
		return row + fill
	}

	on := fmt.Sprintf("\x1b[48;2;%d;%d;%dm", rgb[0], rgb[1], rgb[2])
	row = sgrSeq.ReplaceAllStringFunc(row, func(seq string) string { return keepBackground(seq, on) })

	return on + row + fill + "\x1b[49m"
}

// sgr matches one Select Graphic Rendition escape.
var sgr = regexp.MustCompile("\x1b\\[([0-9;:]*)m")

// KeepBackgrounds is s with every style dropped but its background colours, so the caller can repaint the text in one
// colour while panels and tints stay where they were.
//
//nolint:cyclop // one branch per SGR parameter kind
func KeepBackgrounds(s string) string {
	return sgr.ReplaceAllStringFunc(s, func(seq string) string {
		params := strings.Split(sgr.FindStringSubmatch(seq)[1], ";")

		var kept []string

		for i := 0; i < len(params); i++ {
			switch n := params[i]; {
			case n == "" || n == "0" || n == "49":
				kept = append(kept, "49")
			case n == "48" && i+1 < len(params) && params[i+1] == "2" && i+4 < len(params):
				kept = append(kept, strings.Join(params[i:i+5], ";"))
				i += 4
			case n == "48" && i+2 < len(params) && params[i+1] == "5":
				kept = append(kept, strings.Join(params[i:i+3], ";"))
				i += 2
			case n == "38" && i+1 < len(params) && params[i+1] == "2":
				i += 4
			case n == "38" && i+1 < len(params) && params[i+1] == "5":
				i += 2
			case len(n) == 2 && n[0] == '4' || len(n) == 3 && strings.HasPrefix(n, "10"):
				kept = append(kept, n)
			default:
			}
		}

		if len(kept) == 0 {
			return ""
		}

		return "\x1b[" + strings.Join(kept, ";") + "m"
	})
}
