package dialog

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

// Input is the text of an input row with its cursor and selection, in runes. Anchor equals Cursor when nothing is
// selected.
type Input struct {
	Text           string
	Cursor, Anchor int
}

// view paints the text in width cells: the selection filled, a block cursor at the cursor, and the part of the text
// that keeps the cursor in view when it is longer than the row.
func (in Input) view(palette style.Palette, width int) string {
	runes := []rune(in.Text)
	cursor := min(max(in.Cursor, 0), len(runes))
	from, to := min(in.Anchor, cursor), max(in.Anchor, cursor)

	// Cells left of the cursor must fit with the cursor cell itself.
	start := 0
	for start < cursor && ansi.StringWidth(string(runes[start:cursor]))+1 > width {
		start++
	}

	var out strings.Builder

	for i := start; i <= len(runes); i++ {
		cell := " "
		if i < len(runes) {
			cell = string(runes[i])
		}

		switch {
		case i == cursor && from == to:
			_, _ = out.WriteString("\x1b[7m" + cell + "\x1b[27m") // writes to a [strings.Builder] cannot fail
		case i >= from && i < to:
			// Writes to a [strings.Builder] cannot fail.
			_, _ = out.WriteString(palette.Fill(style.Primary, style.OnPrimary, cell))
		case i < len(runes):
			_, _ = out.WriteString(palette.Fg(style.FgBase, cell)) // writes to a [strings.Builder] cannot fail
		default:
		}
	}

	return ansi.Truncate(out.String(), width, "")
}
