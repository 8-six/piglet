package ctxwindow

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

const (
	previewExcerptLines = 6
	previewIndent       = 2
	childIndent         = 8
)

// previewLines is the preview page: the category's sub-rows, then its biggest items with the start of each. The item
// the keys are on is marked as a list's focused row, the hovered one lit; each item's lines are one click target.
func (v *View) previewLines(palette style.Palette, text, hover int) pageLayout {
	var layout pageLayout

	if v.focus < 0 || v.focus >= len(v.Data.Categories) {
		return layout
	}

	cat := v.Data.Categories[v.focus]

	layout.lines = append(layout.lines, dialog.SectionHeader(palette, cat.Label, text),
		palette.Fg(style.FgSubtle, fmt.Sprintf("%s tokens (%s of the %s)", style.Short(cat.Tokens),
			style.Percent(v.Data.Percent(cat.Tokens, v.Basis)), v.Basis.Name())), "")

	if len(cat.Preview) == 0 {
		return pageLayout{lines: append(layout.lines, palette.Fg(style.FgMostSubtle, "Nothing to preview."))}
	}

	layout.lines = append(layout.lines, dialog.SectionHeader(palette, "Largest items", text))
	layout.tableFrom = len(layout.lines)

	for i, item := range cat.Preview {
		id := strconv.Itoa(i)

		layout.itemLine = append(layout.itemLine, len(layout.lines))
		layout.lines = append(layout.lines, v.previewTitle(palette, item, text, i, hover))
		layout.rowAt = append(layout.rowAt, id)

		shown := 0

		for line := range strings.SplitSeq(item.Excerpt, "\n") {
			for _, piece := range wrapRunes(strings.TrimRight(line, " \t\r"), max(text-previewIndent, 1)) {
				if shown == previewExcerptLines {
					break
				}

				layout.lines = append(layout.lines, strings.Repeat(" ", previewIndent)+palette.Fg(style.FgMostSubtle, piece))
				layout.rowAt = append(layout.rowAt, id)
				shown++
			}
		}

		layout.lines = append(layout.lines, "")
		layout.rowAt = append(layout.rowAt, "")
	}

	layout.tableTo = len(layout.lines)

	return layout
}

// previewTitle is an item's title row on the preview page: the name and the size, marked as a list's focused row when
// the keys are on it and lit when the pointer is.
func (v *View) previewTitle(palette style.Palette, item Item, text, index, hover int) string {
	name := ansi.Truncate(strings.ReplaceAll(item.Title, "\n", " "), max(text-tokenWidth-1, 1), style.Ellipsis)
	title := palette.Bold(style.FgBase, name)
	size := palette.Fg(style.FgSubtle, fmt.Sprintf("%*s", tokenWidth, style.Short(item.Tokens)))
	gap := max(text-ansi.StringWidth(title)-ansi.StringWidth(size), 1)
	row := title + strings.Repeat(" ", gap) + size

	switch index {
	case v.item:
		return palette.Fill(style.Primary, style.OnPrimary, ansi.Strip(row))
	case hover:
		return palette.FgHover(style.FgBase, ansi.Strip(row))
	default:
		return row
	}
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
