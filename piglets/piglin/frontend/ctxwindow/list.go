package ctxwindow

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/states"
	"github.com/8-six/piglin/frontend/style"
)

// listLines is the list page. The table is the grid's legend.
func (v *View) listLines(palette style.Palette, text, hover int) pageLayout {
	var layout pageLayout

	if v.Data.Empty() {
		layout.lines = states.Empty(palette, "No context data yet",
			"The piglin-core extension writes it after the first turn.", text)

		v.addPruning(palette, text, hover, &layout)
		v.addQuota(palette, text, &layout)

		return layout
	}

	layout.lines = append(layout.lines, v.headline(palette, text))

	if v.Grid != "off" {
		layout.lines = append(layout.lines, v.gridLines(palette, text)...)
	}

	layout.lines = append(layout.lines, "", v.usageHeader(palette, text))
	layout.tableFrom = len(layout.lines)

	v.table(palette, text, hover, &layout)
	v.addPruning(palette, text, hover, &layout)

	v.Cursor = min(max(v.Cursor, 0), max(len(layout.itemLine)-1, 0))

	layout.tableTo = layout.tableFrom + len(layout.rowAt)

	v.addQuota(palette, text, &layout)

	return layout
}

// headline is "1k of 128k tokens used" and the share.
func (v *View) headline(palette style.Palette, text int) string {
	prefix := ""
	if v.Data.Estimated {
		prefix = "~"
	}

	left := palette.Bold(style.Text, prefix+style.Short(v.Data.Used)) + palette.Fg(style.TextMuted, " tokens used")
	right := ""

	if v.Data.Window > 0 {
		left = palette.Bold(style.Text, prefix+style.Short(v.Data.Used)) +
			palette.Fg(style.TextMuted, " of "+style.Short(v.Data.Window)+" tokens used")
		right = palette.Bold(style.Text, style.Percent(v.Data.Percent(v.Data.Used, OfWindow)))
	}

	gap := max(text-ansi.StringWidth(left)-ansi.StringWidth(right), 1)

	return ansi.Truncate(left+strings.Repeat(" ", gap)+right, text, style.Ellipsis)
}

// category is how one shows on the map: a colour of the chart, and its glyph on a terminal without colours.
type category struct {
	series int
	mark   string
}

//nolint:gochecknoglobals // a fixed table; two categories far apart on the map share a colour, and the list names both
var categories = map[string]category{
	"system": {0, style.Cell}, "instructions": {1, "#"}, "skills": {2, "%"}, "builtin": {3, "&"}, IDCustom: {4, "+"},
	"calls": {5, "="}, "output": {6, "$"}, "user": {7, "@"}, "assistant": {0, "*"}, IDCompacted: {2, "~"},
}

// categoryCell is a cell of the map in the colour of its category.
func categoryCell(palette style.Palette, id string) string {
	if id == IDFree {
		return palette.Fg(style.Border, style.EmptyCell)
	}

	c, ok := categories[id]
	if !ok { // the buffer, and a category of a newer extension
		return palette.Fg(style.TextSubtle, ":")
	}

	series := style.Series()[c.series]
	if palette.Color(series) == "" {
		return c.mark
	}

	return palette.Fg(series, style.Cell)
}

// cellWidth is the display width of a map glyph.
const cellWidth = 1

// usageHeader is the Usage rule with column labels.
func (v *View) usageHeader(palette style.Palette, text int) string {
	labels := fmt.Sprintf("%*s%*s", tokenWidth, "tokens", percentWidth, "%")
	title := "Window usage"

	if v.Basis == OfContent {
		title = "Content usage"
	}

	room := text - ansi.StringWidth(title) - 1 - ansi.StringWidth(labels) - 1
	if room < 1 {
		return dialog.SectionHeader(palette, title, text)
	}

	rule := palette.Fg(style.Border, strings.Repeat(style.SectionSeparator, room))

	return palette.Bold(style.TextMuted, title+" ") + rule + " " + palette.Fg(style.TextSubtle, labels)
}

// gridShape is the grid size for the given width.
func (v *View) gridShape(text int) (cols, rows int) {
	rows = 3
	if v.Grid == "compact" {
		rows = 1
	}

	if v.Zoom {
		rows = 6
	}

	return text / cellWidth, rows
}

// gridLines is the grid of cells, then the map of glyphs and the size of one cell.
func (v *View) gridLines(palette style.Palette, text int) []string {
	cols, rows := v.gridShape(text)
	if cols < minGrid {
		return nil
	}

	cells := v.Data.Cells(cols * rows)
	if len(cells) == 0 {
		return nil
	}

	out := make([]string, 0, rows+1)

	for r := range rows {
		glyphs := make([]string, 0, cols)

		for c := range cols {
			id := cells[r*cols+c]
			glyph := categoryCell(palette, id)

			glyphs = append(glyphs, glyph)
		}

		out = append(out, strings.Join(glyphs, ""))
	}

	if v.Zoom {
		return out
	}

	return append(out, v.cellCaption(palette, cols*rows))
}

type entry struct {
	row     Row
	child   *Child
	pruning bool
}

func (v *View) items() []entry {
	rows := v.Data.Rows()
	items := make([]entry, 0, len(rows))

	for _, row := range rows {
		items = append(items, entry{row: row})

		for i := range row.Children {
			items = append(items, entry{row: row, child: &row.Children[i]})
		}
	}

	if v.Prune != nil && v.Prune.Shown() {
		items = append(items, entry{pruning: true})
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

// hits names the item rows in view, so a click can tell which it landed on. The list's lines are contiguous.
func (v *View) hits(layout pageLayout) *dialog.ListHit {
	if v.Reading() || layout.tableTo <= layout.tableFrom {
		return nil
	}

	from, to := max(layout.tableFrom, v.Offset()), min(layout.tableTo, v.Offset()+v.Rows())
	if to <= from {
		return nil
	}

	ids := slices.Clone(layout.rowAt[from-layout.tableFrom : to-layout.tableFrom])

	return &dialog.ListHit{Top: dialog.FrameTop + from - v.Offset(), Rows: ids, Selected: -1}
}
