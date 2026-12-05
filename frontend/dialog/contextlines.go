package dialog

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/contextdata"
	"github.com/8-six/pig-crush/frontend/style"
)

const (
	previewExcerptLines = 6
	previewIndent       = 2
	childIndent         = 4
)

// listLines is the list page: the grid, the map, the category table and the footer.
func (v *ContextView) listLines(palette style.Palette, text, hover int) contextLayout {
	var layout contextLayout

	layout.rowLine = make([]int, len(v.Data.Categories))
	for i := range layout.rowLine {
		layout.rowLine[i] = -1
	}

	if v.Data.Empty() {
		layout.lines = []string{palette.Fg(style.FgMostSubtle,
			"No context data yet. The crush extension writes it after the first turn.")}

		return layout
	}

	if v.Grid != "off" {
		layout.lines = append(layout.lines, v.gridLines(palette, text)...)
		layout.lines = append(layout.lines, "")
	}

	layout.lines = append(layout.lines, v.header(palette, "Usage", text))
	layout.tableFrom = len(layout.lines)

	v.table(palette, text, hover, &layout)

	layout.tableTo = len(layout.lines)

	if !v.Zoom {
		layout.lines = append(layout.lines, "", palette.Fg(style.FgMostSubtle,
			ansi.Truncate("Percentages are relative to the "+v.Basis.Name()+".", text, style.Ellipsis)))
		layout.lines = append(layout.lines, v.footerLines(palette, text)...)
	}

	return layout
}

func indexID(index int) string {
	if index < 0 {
		return ""
	}

	return strconv.Itoa(index)
}

// footerLines say the figures are estimates, wrapped.
func (v *ContextView) footerLines(palette style.Palette, text int) []string {
	note := "Estimated context for the next model request. Token counts are approximate"

	lines := wrapWords(note, text)
	out := make([]string, 0, len(lines))

	for _, line := range lines {
		out = append(out, palette.Fg(style.FgMostSubtle, line))
	}

	return out
}

// wrapWords breaks s at spaces into lines of at most width cells.
func wrapWords(s string, width int) []string {
	var lines []string

	line := ""

	for word := range strings.FieldsSeq(s) {
		switch {
		case line == "":
			line = word
		case ansi.StringWidth(line)+1+ansi.StringWidth(word) <= width:
			line += " " + word
		default:
			lines = append(lines, line)
			line = word
		}
	}

	if line != "" {
		lines = append(lines, line)
	}

	return lines
}

// gridLines is the grid of cells, then the map of glyphs and the size of one cell.
func (v *ContextView) gridLines(palette style.Palette, text int) []string {
	cols, rows := v.gridShape(text)
	if cols < contextMinGrid {
		return nil
	}

	cells := v.Data.Cells(cols * rows)
	if len(cells) == 0 {
		return nil
	}

	focus := ""
	if v.Focus >= 0 && v.Focus < len(v.Data.Categories) {
		focus = v.Data.Categories[v.Focus].ID
	}

	out := make([]string, 0, rows+previewExcerptLines)

	for r := range rows {
		glyphs := make([]string, 0, cols)

		for c := range cols {
			id := cells[r*cols+c]
			glyph := categoryGlyph(id)

			if id == focus && !v.Preview {
				glyph = "\x1b[1m" + palette.FgHover(style.FgBase, glyph) + "\x1b[22m"
			} else {
				glyph = categoryPaint(palette, id, glyph)
			}

			glyphs = append(glyphs, glyph)
		}

		out = append(out, strings.Join(glyphs, " "))
	}

	if v.Zoom {
		return out
	}

	out = append(out, "", v.header(palette, "Map", text))

	return append(out, v.legendLines(palette, text, cols*rows)...)
}

// legendLines name each glyph, wrapped, and say what one cell stands for.
func (v *ContextView) legendLines(palette style.Palette, text, cells int) []string {
	rowsOf := v.Data.Rows()
	chips := make([]string, 0, len(rowsOf))

	for _, row := range rowsOf {
		glyph := categoryPaint(palette, row.ID, categoryGlyph(row.ID))
		chips = append(chips, glyph+" "+palette.Fg(style.FgSubtle, row.Label))
	}

	var out []string

	line := ""

	for _, chip := range chips {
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
		fmt.Sprintf("One cell is about %s tokens (%s)", contextdata.Short(size), contextdata.Percent(share))))
}

// rowMark is how a row stands out.
type rowMark int

const (
	markNone rowMark = iota
	markFocus
	markHover
)

// rowLine is one category: the focus marker, its glyph, the label, a dotted leader, the tokens and the percentage.
func (v *ContextView) rowLine(palette style.Palette, row contextdata.Row, text int, mark rowMark) string {
	marker, focused := " ", mark == markFocus
	if focused {
		marker = palette.Bold(style.Primary, glyphFocus)
	}

	label := row.Label

	switch mark { //nolint:exhaustive // an unmarked row is plain
	case markFocus:
		label = palette.Bold(style.FgBase, label)
	case markHover:
		label = palette.FgHover(style.FgSubtle, label)
	default:
		label = palette.Fg(style.FgBase, label)
	}

	return v.leader(palette, marker+" "+categoryPaint(palette, row.ID, categoryGlyph(row.ID))+" "+label,
		row.Tokens, text, style.FgSubtle)
}

func (v *ContextView) childLine(palette style.Palette, child contextdata.Child, text int) string {
	left := strings.Repeat(" ", childIndent) + palette.Fg(style.FgMostSubtle, child.Label)

	return v.leader(palette, left, child.Tokens, text, style.FgMostSubtle)
}

// leader pads left with dots up to the tokens and the percentage, right-aligned in text cells.
func (v *ContextView) leader(palette style.Palette, left string, tokens, text int, figures style.Token) string {
	percent := contextdata.Percent(v.Data.Percent(tokens, v.Basis))
	right := palette.Fg(figures, fmt.Sprintf("%*s", contextTokens, contextdata.Short(tokens))) +
		palette.Fg(style.FgMostSubtle, fmt.Sprintf("%*s", contextPercent, percent))

	room := text - ansi.StringWidth(right)
	left = ansi.Truncate(left, max(room-2, 0), style.Ellipsis) //nolint:mnd // a dot and a space at least

	dots := max(room-ansi.StringWidth(left)-1, 1)

	return left + " " + palette.Fg(style.Separator, strings.Repeat(glyphLeader, dots-1)) + right
}

// previewLines is the preview page: the category's sub-rows, then its biggest items with the start of each.
func (v *ContextView) previewLines(palette style.Palette, text int) contextLayout {
	var layout contextLayout

	if v.Focus < 0 || v.Focus >= len(v.Data.Categories) {
		return layout
	}

	cat := v.Data.Categories[v.Focus]

	layout.lines = append(layout.lines, v.header(palette, cat.Label, text),
		palette.Fg(style.FgSubtle, fmt.Sprintf("%s tokens (%s of the %s)", contextdata.Short(cat.Tokens),
			contextdata.Percent(v.Data.Percent(cat.Tokens, v.Basis)), v.Basis.Name())), "")

	if len(cat.Preview) == 0 {
		return contextLayout{lines: append(layout.lines, palette.Fg(style.FgMostSubtle, "Nothing to preview."))}
	}

	layout.lines = append(layout.lines, v.header(palette, "Largest items", text))

	for _, item := range cat.Preview {
		name := ansi.Truncate(strings.ReplaceAll(item.Title, "\n", " "), max(text-contextTokens-1, 1), style.Ellipsis)
		title := palette.Bold(style.FgBase, name)
		size := palette.Fg(style.FgSubtle, fmt.Sprintf("%*s", contextTokens, contextdata.Short(item.Tokens)))
		gap := max(text-ansi.StringWidth(title)-ansi.StringWidth(size), 1)

		layout.lines = append(layout.lines, title+strings.Repeat(" ", gap)+size)

		shown := 0

		for line := range strings.SplitSeq(item.Excerpt, "\n") {
			for _, piece := range wrapRunes(strings.TrimRight(line, " \t\r"), max(text-previewIndent, 1)) {
				if shown == previewExcerptLines {
					break
				}

				layout.lines = append(layout.lines, strings.Repeat(" ", previewIndent)+palette.Fg(style.FgMostSubtle, piece))
				shown++
			}
		}

		layout.lines = append(layout.lines, "")
	}

	return layout
}

// wrapRunes cuts s into pieces of at most width cells.
func wrapRunes(s string, width int) []string {
	if s == "" {
		return []string{""}
	}

	var pieces []string

	for ansi.StringWidth(s) > width {
		piece := ansi.Truncate(s, width, "")
		pieces = append(pieces, piece)
		s = strings.TrimPrefix(s, piece)
	}

	return append(pieces, s)
}

// table appends one line per row and sub-row of the category list, noting where each category's row is.
func (v *ContextView) table(palette style.Palette, text, hover int, layout *contextLayout) {
	for _, row := range v.Data.Rows() {
		if row.Index >= 0 {
			layout.rowLine[row.Index] = len(layout.lines)
		}

		layout.lines = append(layout.lines, v.rowLine(palette, row, text, v.markOf(row, hover)))
		layout.rowAt = append(layout.rowAt, indexID(row.Index))

		for _, child := range row.Children {
			layout.lines = append(layout.lines, v.childLine(palette, child, text))
			layout.rowAt = append(layout.rowAt, "")
		}
	}
}

// markOf is how a row stands out: focused by the keys, or hovered by the pointer.
func (v *ContextView) markOf(row contextdata.Row, hover int) rowMark {
	switch {
	case row.Index < 0:
		return markNone
	case row.Index == v.Focus:
		return markFocus
	case row.Index == hover:
		return markHover
	default:
		return markNone
	}
}
