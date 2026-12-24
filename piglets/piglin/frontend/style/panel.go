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

	return p.Band(token, row+strings.Repeat(" ", max(0, width-cells)))
}

// Band is Panel for a row that is as wide as the panel already. It does not measure the row, which costs more than
// painting it.
func (p Palette) Band(token Token, row string) string {
	rgb, ok := p.rgb(token)
	if !ok {
		return row
	}

	var buf [len("\x1b[48;2;255;255;255m")]byte

	on := appendColor(buf[:0], true, rgb)
	out := make([]byte, 0, len(on)+len(row)+len(on)+len(bandOff))
	out = append(out, on...)
	done := 0 // the bytes of row written

	for _, at := range endings(row) {
		out = append(append(out, row[done:at]...), on...)
		done = at
	}

	return string(append(append(out, row[done:]...), bandOff...))
}

// endings are the offsets after each SGR sequence of row that leaves the text without a background.
func endings(row string) []int {
	var found []int

	for at := 0; ; {
		start := strings.Index(row[at:], "\x1b[")
		if start < 0 {
			return found
		}

		start += at
		at = start + len("\x1b[")

		for at < len(row) && (row[at] >= '0' && row[at] <= '9' || row[at] == ';' || row[at] == ':') {
			at++
		}

		if at < len(row) && row[at] == 'm' && endsBackground(row[start:at+1]) {
			found = append(found, at+1)
		}
	}
}

// endsBackground reports whether an SGR sequence leaves the text without a background.
func endsBackground(seq string) bool {
	ends := false

	// an extended colour is its opener, a kind (kind is true when that comes next) and skip more parameters
	skip, kind := 0, false

	for param := range strings.SplitSeq(seq[2:len(seq)-1], ";") {
		switch {
		case kind:
			kind, skip = false, extendedColor(param)-1
		case skip > 0:
			skip--
		case param == "" || param == "0" || param == "49":
			ends = true
		case param == "38" || param == "48" || param == "58":
			ends = ends && param != "48"
			kind = true
		default:
		}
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
