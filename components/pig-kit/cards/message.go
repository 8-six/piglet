package cards

import (
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
)

// Message is a message drawn as a card: a rail in the colour of its outcome, a header and the rows under it. Detail
// says the outcome too, as the colour alone does not reach everyone.
type Message struct {
	Token  string // of the rail
	Name   string // what the card is of, in bold
	Target string
	Detail string // muted, after the target
	Body   []string
}

// Rows draws the card for a screen of width cells.
func (m Message) Rows(p rowtext.Paint, width int) []string {
	parts := make([]string, 0, 3) //nolint:mnd // the name, the target and the detail
	parts = append(parts, p.Strong(rowtext.TokenText, m.Name))
	left := MessageWidth(width) - rowtext.Visible(m.Name)

	for _, part := range []struct{ token, text string }{
		{rowtext.TokenText, m.Target}, {rowtext.TokenDim, m.Detail},
	} {
		if left -= len(headerGap); part.text == "" || left <= 0 {
			left += len(headerGap)

			continue
		}

		text := rowtext.Cut(part.text, left)
		left -= rowtext.Visible(text)
		parts = append(parts, p.Do(part.token, text))
	}

	rail := p.Do(m.Token, rowtext.GlyphRail) + " "
	rows := append(make([]string, 0, len(m.Body)+1), rail+strings.Join(parts, headerGap))

	for _, row := range m.Body {
		rows = append(rows, rail+row)
	}

	return rows
}

const (
	headerGap = "  " // between the parts of a header
	railCells = 2    // the rail and the blank after it
	padCells  = 2    // kept free on the right, as on the left of the text
)

// PathRows is a path as rows of a card. An open card wraps it; a closed one shows one row, which keeps the end.
func PathRows(path string, width int, open bool) []string { //nolint:revive // open or closed is what a card is
	room := MessageWidth(width)
	if open {
		return rowtext.Wrap(path, room)
	}

	r := []rune(path)
	if len(r) > room {
		return []string{rowtext.GlyphEllipsis + string(r[len(r)-room+1:])}
	}

	return []string{path}
}

// MessageWidth is the room of a card's text on a screen of width cells.
func MessageWidth(width int) int { return max(width-railCells-padCells, 1) }
