package style

// Painting rows on Pi's panels: a background that holds across the styles inside a row.

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

var sgrSeq = regexp.MustCompile(`\x1b\[[0-9;:]*m`)

// keepBackground rewrites an SGR sequence to keep the block's background.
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

// Shade is the background share percent toward the token.
func (p Palette) Shade(token Token, share int) (rgb [3]int, ok bool) {
	a, okA := p.rgb(BgBase)
	b, okB := p.rgb(token)

	if !okA || !okB {
		return rgb, false
	}

	t := float64(min(max(share, 0), percent)) / percent

	return [3]int{lerp(a[0], b[0], t), lerp(a[1], b[1], t), lerp(a[2], b[2], t)}, true
}

// Panel fills row to width on the background token.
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

// Hardwrap breaks the lines of text at width cells, after a space when there is one, and keeps every character.
func Hardwrap(text string, width int) []string {
	var rows []string

	for line := range strings.SplitSeq(text, "\n") {
		plain := ansi.Strip(line)
		from, total := 0, ansi.StringWidth(plain)

		for total-from > width {
			piece := ansi.Truncate(plain, width, "")
			if at := strings.LastIndex(piece, " ") + 1; strings.TrimSpace(piece[:at]) != "" {
				piece = piece[:at]
			}

			to := from + max(1, ansi.StringWidth(piece))
			rows = append(rows, ansi.Cut(line, from, to))
			plain, from = strings.TrimPrefix(plain, piece), to
		}

		rows = append(rows, ansi.TruncateLeft(line, from, ""))
	}

	return carryStyles(rows)
}

// carryStyles opens each row with the style the row before left on.
func carryStyles(rows []string) []string {
	open := ""

	for i, row := range rows {
		rows[i] = open + row

		for _, seq := range sgrSeq.FindAllString(row, -1) {
			if seq == "\x1b[m" || seq == "\x1b[0m" {
				open = ""
			} else {
				open += seq
			}
		}
	}

	return rows
}

// sgr matches one Select Graphic Rendition escape.
var sgr = regexp.MustCompile("\x1b\\[([0-9;:]*)m")

// KeepBackgrounds drops every style but background colors.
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
