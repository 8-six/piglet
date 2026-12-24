package cards

import (
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
)

// Message is a message drawn as a card: the glyph of its outcome, a header and the rows indented under it.
type Message struct {
	Token  string // of the outcome: success, warning, error, or another for a note
	Name   string // what the card is of, in bold
	Target string
	Detail string // muted, after the target
	Body   []string
}

// Rows draws the card for a screen of width cells.
func (m Message) Rows(p rowtext.Paint, width int) []string {
	parts := make([]string, 0, 3) //nolint:mnd // the name, the target and the detail
	parts = append(parts, p.Strong(rowtext.TokenText, m.Name))
	left := max(width-markCells-padCells, 1) - rowtext.Visible(m.Name)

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

	rows := append(make([]string, 0, len(m.Body)+1), p.Do(m.Token, m.mark().Lead())+strings.Join(parts, headerGap))

	for _, row := range m.Body {
		rows = append(rows, strings.Repeat(" ", bodyIndent)+row)
	}

	return rows
}

const (
	headerGap  = "  " // between the parts of a header
	markCells  = 2    // the glyph and the blank after it
	bodyIndent = 4    // before the rows under the header
	padCells   = 2    // kept free on the right
)

// mark is the glyph of the outcome.
func (m Message) mark() icon.Icon {
	switch m.Token {
	case rowtext.TokenSuccess:
		return icon.Done
	case rowtext.TokenWarning:
		return icon.Warning
	case rowtext.TokenError:
		return icon.Failed
	default:
		return icon.Info
	}
}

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

// MessageWidth is the room of the rows under a card's header on a screen of width cells.
func MessageWidth(width int) int { return max(width-bodyIndent-padCells, 1) }
