package page

import (
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
)

// item is one choice of a list: one line, or two where a line has no room for all of it.
type item [][]piece

// piece is text in one colour.
type piece struct{ token, text string }

// barCells are the scrollbar's column and the blank before it, kept also when all rows show.
const barCells = 2

// drawList adds the items that fit in rows lines to out, at being the focused one. Every item has the same lines.
func (p *Page) drawList(out []string, items []item, at, rows, width int) []string {
	if len(items) == 0 {
		return out
	}

	lines := len(items[0])
	page := max(rows/lines, 1)
	from := window(at, len(items), page)
	to := min(from+page, len(items))

	var drawn []string

	for i := from; i < to; i++ {
		for n, line := range items[i] {
			p.hits[len(out)+len(drawn)] = i
			drawn = append(drawn, p.drawLine(line, n == 0, i == at, width-barCells))
		}
	}

	return append(out, p.scrollbar(drawn, from*lines, len(items)*lines, width)...)
}

// drawLine draws a line of an item, in the band when it has the focus. A line with a text cursor has no band, which
// would hide it.
//
//nolint:revive // first and focus are how the line looks
func (p *Page) drawLine(line []piece, first, focus bool, width int) string {
	lead := strings.Repeat(" ", cursorCells)
	if first && focus {
		lead = icon.Cursor.Lead()
	}

	var plain, painted strings.Builder // whose writes cannot fail

	typing := false

	for _, part := range line {
		drawn := p.Paint.Do(part.token, part.text)
		if part.token == tokenField {
			drawn, typing = p.field(part.text), true
		}

		_, _ = plain.WriteString(part.text)
		_, _ = painted.WriteString(drawn)
	}

	if focus && !typing {
		return p.band(bandSelected, lead+plain.String(), width)
	}

	return p.Paint.Do(rowtext.TokenAccent, lead) + painted.String()
}

// tokenField marks the piece that is a text field being typed in.
const tokenField = "field"

// field is typed text with the block cursor after it. Without colours there is no screen to type on.
func (p *Page) field(text string) string {
	if p.Paint == nil {
		return text
	}

	return p.Paint.Do(rowtext.TokenText, text) + "\x1b[7m \x1b[27m"
}

// The backgrounds of PiG's theme that the screen uses.
const (
	bandSelected = "selectedBg"    // the focused row
	bandField    = "toolPendingBg" // a text field
)

// band draws text across width on a background.
func (p *Page) band(token, text string, width int) string {
	text += strings.Repeat(" ", max(width-rowtext.Visible(text), 0))
	if p.Band == nil {
		return text
	}

	return p.Band(token, text)
}

// scrollbar puts the bar beside rows, which start at from of total lines.
func (p *Page) scrollbar(rows []string, from, total, width int) []string {
	view := len(rows)
	if view == 0 || total <= view {
		return rows
	}

	size := max(view*view/total, 1)
	start := from * (view - size) / (total - view)

	for i, row := range rows {
		if i >= start && i < start+size {
			gap := strings.Repeat(" ", max(width-1-rowtext.Visible(row), 0))
			rows[i] = row + gap + p.Paint.Do(rowtext.TokenDim, rowtext.GlyphThumb)
		}
	}

	return rows
}

// window is the first row to draw so that at shows among page of total rows.
func window(at, total, page int) int {
	const half = 2

	return max(min(at-page/half, total-page), 0)
}
