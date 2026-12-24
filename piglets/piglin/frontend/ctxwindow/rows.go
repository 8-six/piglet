package ctxwindow

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/style"
)

// rowMark is how a row stands out.
type rowMark int

const (
	markNone rowMark = iota
	markFocus
	markHover
)

// itemLine draws a category row. The swatch keeps its color, to match the grid.
func (v *View) itemLine(palette style.Palette, it entry, text int, mark rowMark) string {
	return v.swatchLine(palette, it.row.ID, it.row.Label, it.row.Tokens, text, mark)
}

// swatchLine is a swatch and the label with figures aligned to the column headings.
func (v *View) swatchLine(palette style.Palette, id, label string, tokens, text int, mark rowMark) string {
	swatch := categoryCell(palette, id) + " "
	rest := max(text-ansi.StringWidth(swatch), 1)
	line := v.figures(palette, palette.Fg(style.Text, label), tokens, rest, style.TextMuted)

	return v.markLine(palette, swatch, line, mark)
}

// markLine is a row of the pane: the lead, which keeps its colours, and the line.
func (v *View) markLine(palette style.Palette, lead, line string, mark rowMark) string {
	width := dialog.Side + ansi.StringWidth(lead+line)

	switch mark { //nolint:exhaustive // the rest is a plain row
	case markFocus:
		return palette.FocusRow(" "+lead+palette.Bold(style.Text, ansi.Strip(line)), width)
	case markHover:
		return palette.HoverRow(strings.Repeat(" ", dialog.Side)+lead+line, width)
	default:
		return lead + line
	}
}

func (v *View) childLine(palette style.Palette, child Child, text int, mark rowMark) string {
	left := strings.Repeat(" ", childIndent) + palette.Fg(style.TextSubtle, child.Label)

	return v.markLine(palette, "", v.figures(palette, left, child.Tokens, text, style.TextSubtle), mark)
}

// figures separates the label from the token and percentage columns with whitespace.
func (v *View) figures(palette style.Palette, left string, tokens, text int, figures style.Token) string {
	percent := style.Percent(v.Data.Percent(tokens, v.Basis))
	right := palette.Fg(figures, fmt.Sprintf("%*s", tokenWidth, style.Short(tokens))) +
		palette.Fg(style.TextSubtle, fmt.Sprintf("%*s", percentWidth, percent))

	room := max(text-ansi.StringWidth(right), 0)
	left = ansi.Truncate(left, max(room-1, 0), style.Ellipsis)

	return dialog.PadTo(left, room) + right
}

// table appends one line per visible item and per child of an open row, noting where each item's line is.
func (v *View) table(palette style.Palette, text, hover int, layout *pageLayout) {
	for i, it := range v.items() {
		if it.pruning {
			break
		}

		layout.itemLine = append(layout.itemLine, len(layout.lines))
		layout.rowAt = append(layout.rowAt, strconv.Itoa(i))

		mark := v.markOf(i, hover)
		if it.child == nil {
			layout.lines = append(layout.lines, v.itemLine(palette, it, text, mark))
		} else {
			layout.lines = append(layout.lines, v.childLine(palette, *it.child, text, mark))
		}
	}

	// Free space has no preview, so it takes no focus, but it has cells in the grid and so a row here.
	if v.Data.Window > 0 {
		layout.lines = append(layout.lines, v.swatchLine(palette, IDFree, "Free space", v.Data.Free(), text, markNone))
		layout.rowAt = append(layout.rowAt, "")
	}
}
