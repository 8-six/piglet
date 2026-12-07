package ctxwindow

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

type entry struct{ row Row }

func (v *View) items() []entry {
	rows := v.Data.Rows()
	items := make([]entry, 0, len(rows))

	for _, row := range rows {
		items = append(items, entry{row: row})
	}

	return items
}

func (v *View) current() (entry, bool) {
	items := v.items()
	if len(items) == 0 {
		return entry{}, false
	}

	return items[min(max(v.Cursor, 0), len(items)-1)], true
}

// rowMark is how a row stands out.
type rowMark int

const (
	markNone rowMark = iota
	markFocus
	markHover
)

// itemLine draws a category with the same selection colours as other lists.
func (v *View) itemLine(palette style.Palette, it entry, text int, mark rowMark) string {
	left := categoryCell(palette, it.row.ID) + " " + palette.Fg(style.FgBase, it.row.Label)

	line := v.leader(palette, left, it.row.Tokens, text, style.FgSubtle)
	if mark == markFocus {
		return palette.Fill(style.Primary, style.OnPrimary, ansi.Strip(line))
	}

	if mark == markHover {
		return palette.FgHover(style.FgBase, ansi.Strip(line))
	}

	return line
}

func (v *View) childLine(palette style.Palette, child Child, text int) string {
	left := strings.Repeat(" ", childIndent) + palette.Fg(style.FgMostSubtle, child.Label)

	return v.leader(palette, left, child.Tokens, text, style.FgMostSubtle)
}

// leader pads left with dots up to the tokens and the percentage, right-aligned in text cells.
func (v *View) leader(palette style.Palette, left string, tokens, text int, figures style.Token) string {
	percent := style.Percent(v.Data.Percent(tokens, v.Basis))
	right := palette.Fg(figures, fmt.Sprintf("%*s", tokenWidth, style.Short(tokens))) +
		palette.Fg(style.FgMostSubtle, fmt.Sprintf("%*s", percentWidth, percent))

	room := text - ansi.StringWidth(right)
	left = ansi.Truncate(left, max(room-2, 0), style.Ellipsis) //nolint:mnd // a dot and a space at least

	dots := max(room-ansi.StringWidth(left)-1, 1)

	return left + " " + palette.Fg(style.Separator, strings.Repeat(style.DetailSeparator, dots-1)) + right
}

// table appends one line per visible item and per child of an open row, noting where each item's line is.
func (v *View) table(palette style.Palette, text, hover int, layout *pageLayout) {
	for i, it := range v.items() {
		layout.itemLine = append(layout.itemLine, len(layout.lines))
		layout.lines = append(layout.lines, v.itemLine(palette, it, text, v.markOf(i, hover)))
		layout.rowAt = append(layout.rowAt, strconv.Itoa(i))

		for _, child := range it.row.Children {
			layout.lines = append(layout.lines, v.childLine(palette, child, text))
			layout.rowAt = append(layout.rowAt, "")
		}
	}
}

// markOf is how an item stands out: focused by the keys, or hovered by the pointer.
func (v *View) markOf(index, hover int) rowMark {
	switch index {
	case v.Cursor:
		return markFocus
	case hover:
		return markHover
	default:
		return markNone
	}
}
