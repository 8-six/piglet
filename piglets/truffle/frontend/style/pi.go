package style

// Painting rows on Pi's panels: a background that holds across the styles inside a row.

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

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

// Shade is the colour share percent of the way from BgBase to the token, the background given a block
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
