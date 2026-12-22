package ctxwindow

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/prune"
	"github.com/8-six/truffle/frontend/style"
)

// plain acts on a typed character: the overlay's own letters, and the reading keys every viewer has.
func (v *View) plain(text string) Action {
	switch text {
	case "q":
		if v.back() {
			return Close
		}
	case "c":
		return Copy
	case "r":
		return Refresh
	case "w":
		v.Basis = v.Basis.Toggled()
	case "z":
		v.Zoom = !v.Zoom
		v.Follow()
	case "p":
		v.previewOrBack()
	default:
		return v.command(dialog.ReadingCommand(text))
	}

	return None
}

const (
	previewExcerptLines = 6
	previewIndent       = 2
	childIndent         = 4 // two cells in from the parent's label
)

// cellCaption says what one cell of the grid stands for; the table below names the colours.
func (v *View) cellCaption(palette style.Palette, cells int) string {
	size := v.Data.CellTokens(cells)

	return palette.Fg(style.FgMostSubtle, "~"+style.Short(size)+" tokens per cell")
}

// previewLines is the preview page: the category's sub-rows, then its biggest items with the start of each.
func (v *View) previewLines(palette style.Palette, text, hover int) pageLayout {
	var layout pageLayout

	if v.focus < 0 || v.focus >= len(v.Data.Categories) {
		return layout
	}

	cat := v.previewCategory()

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

// wrapRunes wraps s to width cells at word ends, breaking a word only when it is wider than width.
func wrapRunes(s string, width int) []string {
	if s == "" {
		return []string{""}
	}

	return strings.Split(ansi.Wrap(s, max(width, 1), ""), "\n")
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
		return palette.Fill(style.SelBg, style.SelFg, ansi.Strip(row))
	case hover:
		return palette.FgHover(style.FgBase, ansi.Strip(row))
	default:
		return row
	}
}

// addPruning ends the page with the Pruning section, after a blank line, and notes where it starts.
func (v *View) addPruning(palette style.Palette, text, hover int, layout *pageLayout) {
	if v.Prune == nil || !v.Prune.Shown() {
		return
	}

	if len(layout.lines) > 0 {
		layout.lines = append(layout.lines, "")
		if layout.tableFrom > 0 {
			layout.rowAt = append(layout.rowAt, "")
		}
	}

	if layout.tableFrom == 0 {
		layout.tableFrom = len(layout.lines)
	}

	glyph := style.DisclosureClosed
	if v.pruningOpen {
		glyph = style.DisclosureOpen
	}

	layout.pruneAt = len(layout.lines)
	at := len(layout.itemLine)
	header := dialog.SectionHeader(palette, glyph+" Pruning", text)

	layout.itemLine = append(layout.itemLine, len(layout.lines))
	layout.rowAt = append(layout.rowAt, strconv.Itoa(at))
	layout.lines = append(layout.lines, v.markLine(palette, header, v.markOf(at, hover)))
	layout.tableTo = len(layout.lines)

	if v.pruningOpen {
		lines := prune.Lines(palette, *v.Prune, v.Now, text)
		layout.lines = append(layout.lines, lines[1:]...)
	}
}

func (v *View) addQuota(palette style.Palette, text int, layout *pageLayout) {
	if lines := v.Quota.SummaryLines(palette, text); len(lines) > 0 {
		layout.lines = append(layout.lines, "")
		layout.lines = append(layout.lines, lines...)
	}
}
