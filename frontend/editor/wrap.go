// Package editor paints Crush's prompt: glyphs, placeholders, a height that grows with the text, the cursor, attachment
// chips and the help row under it.
package editor

import (
	"strings"
	"unicode/utf16"

	"github.com/charmbracelet/x/ansi"
)

const (
	// PromptWidth is the cells of the prompt glyph; the text starts after it.
	PromptWidth = 4
	// MinTextRows and MaxTextRows bound the text area's height.
	MinTextRows = 3
	// MaxTextRows is the tallest the text area grows before it scrolls.
	MaxTextRows = 15

	blankBelow = 1 // the margin row under the text
)

// Layout is the text soft-wrapped to a width, with the cursor's place in it.
type Layout struct {
	Rows []string
	// CursorRow and CursorCol are counted in rows and cells.
	CursorRow, CursorCol int
}

// Wrap breaks text into rows of at most width cells; cursor is a UTF-16 offset into text.
func Wrap(text string, cursor, width int) Layout {
	width = max(1, width)
	lay := Layout{}
	offset := 0

	for line := range strings.SplitSeq(text, "\n") {
		lay.addLine([]rune(line), offset, cursor, width)
		offset += len(utf16.Encode([]rune(line))) + 1
	}

	return lay
}

func (l *Layout) addLine(runes []rune, start, cursor, width int) {
	var row strings.Builder

	rowWidth, offset := 0, start

	flush := func() {
		l.Rows = append(l.Rows, row.String())
		row.Reset()

		rowWidth = 0
	}

	for _, r := range runes {
		cells := ansi.StringWidth(string(r))
		if rowWidth+cells > width && rowWidth > 0 {
			flush()
		}

		if offset == cursor {
			l.CursorRow, l.CursorCol = len(l.Rows), rowWidth
		}

		_, _ = row.WriteRune(r)

		rowWidth += cells
		offset += len(utf16.Encode([]rune{r}))
	}

	if offset == cursor {
		if rowWidth >= width {
			flush()
		}

		l.CursorRow, l.CursorCol = len(l.Rows), rowWidth
	}

	l.Rows = append(l.Rows, row.String())
}

// Height is the dock rows the editor needs for text at the given text width: the text rows, the blank row below and,
// only with chips, the chip row.
func Height(text string, cursor, width int) int {
	rows := len(Wrap(text, cursor, width-PromptWidth).Rows)

	height := min(max(rows, MinTextRows), MaxTextRows) + blankBelow
	if len(Chips(text)) > 0 {
		height++
	}

	return height
}

// window picks the h rows to show so that the cursor row is among them.
func window(total, cursorRow, h int) (from, to int) {
	if total <= h {
		return 0, total
	}

	from = min(max(cursorRow-(h-1), 0), total-h)

	return from, from + h
}
