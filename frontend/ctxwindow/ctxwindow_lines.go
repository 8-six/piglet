package ctxwindow

import (
	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

// noContext is the page when the extension has written no figures, in words.
const noContext = "No context data yet. The crush extension writes it after the first turn."

// listLines is the list page: the grid, the map, the category table and the footer.
func (v *View) listLines(palette style.Palette, text, hover int) pageLayout {
	var layout pageLayout

	if v.Data.Empty() {
		layout.lines = dialog.Wrap(palette, style.FgMostSubtle, noContext, text)

		v.addPruning(palette, text, &layout)

		return layout
	}

	if v.Grid != "off" {
		layout.lines = append(layout.lines, v.gridLines(palette, text)...)
		layout.lines = append(layout.lines, "")
	}

	layout.lines = append(layout.lines, dialog.SectionHeader(palette, "Usage", text))
	layout.lines = append(layout.lines,
		dialog.ValueLine(palette, "Model "+v.Data.Model, v.Data.Summary(), text, style.FgBase))
	layout.tableFrom = len(layout.lines)

	v.table(palette, text, hover, &layout)

	v.Cursor = min(max(v.Cursor, 0), max(len(layout.itemLine)-1, 0))

	layout.tableTo = len(layout.lines)

	v.addPruning(palette, text, &layout)

	return layout
}
