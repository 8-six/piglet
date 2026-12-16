package ctxwindow

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

// shade is a category's colour: one theme token, or halfway between two.
type shade struct{ from, to style.Token }

// categoryShades gives every category its own colour, as the map and the list draw one glyph for all. The buffer and
// free space are the two greys, the buffer the lighter.
//
//nolint:gochecknoglobals // one fixed colour per category
var categoryShades = map[string]shade{
	"system": {style.Primary, ""}, "instructions": {style.Secondary, ""}, "skills": {style.Info, ""},
	"builtin": {style.Success, ""}, IDCustom: {style.Warning, ""}, "calls": {style.Success, style.Info},
	"output": {style.Warning, style.Error}, "user": {style.FgBase, ""}, "assistant": {style.Primary, style.FgBase},
	IDCompacted: {style.Info, style.FgBase}, IDBuffer: {style.FgSubtle, ""},
	IDFree: {style.FgMostSubtle, ""},
}

// categoryCell is the one glyph in a category's colour, from theme tokens only.
func categoryCell(palette style.Palette, id string) string {
	text := style.Cell

	sh, ok := categoryShades[id]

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

// gridShape is the cells across and down for text cells of room: as many as fit the width, a glyph each, and a height
// that depends on the mode.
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

	out := make([]string, 0, rows+previewExcerptLines)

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

	out = append(out, "", dialog.SectionHeader(palette, "Map", text))

	return append(out, v.legendLines(palette, text, cols*rows)...)
}

// legendLines name each glyph, wrapped, and say what one cell stands for.
func (v *View) legendLines(palette style.Palette, text, cells int) []string {
	var out []string

	line := ""

	for _, row := range v.Data.ChartRows() {
		chip := categoryCell(palette, row.ID) + " " + palette.Fg(style.FgSubtle, row.Label)
		if line != "" && ansi.StringWidth(line)+2+ansi.StringWidth(chip) > text {
			out = append(out, line)
			line = ""
		}

		if line != "" {
			line += "  "
		}

		line += chip
	}

	if line != "" {
		out = append(out, line)
	}

	size := v.Data.CellTokens(cells)
	base := v.Data.Window

	if base <= 0 {
		base = v.Data.Used
	}

	share := 0.0
	if base > 0 {
		share = float64(size) * 100 / float64(base) //nolint:mnd // percent
	}

	return append(out, palette.Fg(style.FgMostSubtle,
		fmt.Sprintf("One cell is about %s tokens (%s)", style.Short(size), style.Percent(share))))
}
