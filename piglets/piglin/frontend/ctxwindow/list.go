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

	left := palette.Bold(style.FgBase, prefix+style.Short(v.Data.Used)) + palette.Fg(style.FgSubtle, " tokens used")
	right := ""

	if v.Data.Window > 0 {
		left = palette.Bold(style.FgBase, prefix+style.Short(v.Data.Used)) +
			palette.Fg(style.FgSubtle, " of "+style.Short(v.Data.Window)+" tokens used")
		right = palette.Bold(style.FgBase, style.Percent(v.Data.Percent(v.Data.Used, OfWindow)))
	}

	gap := max(text-ansi.StringWidth(left)-ansi.StringWidth(right), 1)

	return ansi.Truncate(left+strings.Repeat(" ", gap)+right, text, style.Ellipsis)
}

// shade is a category's colour, one theme token or halfway between two, and its glyph on a terminal without colours.
type shade struct {
	from, to style.Token
	mark     string
}

//nolint:gochecknoglobals // fixed colours
var categoryShades = map[string]shade{
	"system": {style.Primary, "", style.Cell}, "instructions": {style.Secondary, "", "#"},
	"skills": {style.Info, "", "%"}, "builtin": {style.Success, "", "&"}, IDCustom: {style.Warning, "", "+"},
	"calls": {style.Success, style.Info, "="}, "output": {style.Warning, style.Error, "$"},
	"user": {style.FgBase, "", "@"}, "assistant": {style.Primary, style.FgBase, "*"},
	IDCompacted: {style.Info, style.FgBase, "~"}, IDBuffer: {style.FgSubtle, "", ":"},
}

// categoryCell draws used space and the buffer as blocks over a quiet free-space track.
func categoryCell(palette style.Palette, id string) string {
	if id == IDFree {
		return palette.Track(style.BarTrack)
	}

	text := style.Cell

	sh, ok := categoryShades[id]
	if ok && len(palette) == 0 {
		text = sh.mark
	}

	switch {
	case !ok:
		return palette.Fg(style.FgMoreSubtle, text)
	case sh.to == "":
		return palette.Fg(sh.from, text)
	default:
		return palette.Mix(sh.from, sh.to, halfway, text)
	}
}

const halfway = 50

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

	rule := palette.Fg(style.Separator, strings.Repeat(style.SectionSeparator, room))

	return palette.Bold(style.TextMuted, title+" ") + rule + " " + palette.Fg(style.FgMostSubtle, labels)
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
