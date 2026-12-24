package style

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

var sgrSeq = regexp.MustCompile(`\x1b\[[0-9;:]*m`)

// Panel fills row to width on the background token. The styles inside the row keep their own backgrounds, and where one
// ends the panel's goes on, so the panel has no holes.
func (p Palette) Panel(token Token, row string, width int) string {
	cells := ansi.StringWidth(row)
	if cells > width {
		row = ansi.Truncate(row, width, "")
		cells = ansi.StringWidth(row) // a wide character at the edge leaves a cell free
	}

	fill := strings.Repeat(" ", max(0, width-cells))

	rgb, ok := p.rgb(token)
	if !ok {
		return row + fill
	}

	on := string(appendColor(nil, true, rgb))
	row = sgrSeq.ReplaceAllStringFunc(row, func(seq string) string {
		if endsBackground(seq) {
			return seq + on
		}

		return seq
	})

	return on + row + fill + bandOff
}

// endsBackground reports whether an SGR sequence leaves the text without a background.
func endsBackground(seq string) bool {
	ends := false

	for params := strings.Split(seq[2:len(seq)-1], ";"); len(params) > 0; {
		used := 1

		switch params[0] {
		case "", "0", "49":
			ends = true
		case "38", "48", "58":
			ends = ends && params[0] != "48"
			if len(params) > 1 {
				used += extendedColor(params[1])
			}
		default:
		}

		params = params[min(used, len(params)):]
	}

	return ends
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

// Faded is plain text as the screen behind a dialog.
func (p Palette) Faded(plain string) string { return p.Fg(TextDisabled, plain) }
