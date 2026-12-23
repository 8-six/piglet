package dialog

import (
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
	"github.com/8-six/piglin/frontend/truncate"
)

// HighlightRow paints a selectable row using the shared list selection and hover styles.
func HighlightRow(palette style.Palette, row string, width int, focused, hovered bool) string { //nolint:revive
	row = PadRight(row, width)
	if focused {
		plain := ansi.Strip(row)
		if plain == "" {
			return palette.Fill(style.SelBg, style.SelFg, icon.Cursor.String())
		}

		return palette.Fill(style.SelBg, style.SelFg, icon.Cursor.String()+plain[1:])
	}

	if hovered {
		return palette.FgHover(style.FgBase, ansi.Strip(row))
	}

	return row
}

// SectionHeader is "Title ─────" to width.
func SectionHeader(palette style.Palette, title string, width int) string {
	rule := strings.Repeat(style.SectionSeparator, max(0, width-ansi.StringWidth(title)-1))

	return palette.Bold(style.TextMuted, title+" ") + palette.Fg(style.Separator, rule)
}

// KeyValue is a detail line: the key dim in a column of keyWidth cells, then the value.
func KeyValue(palette style.Palette, key, value string, keyWidth int) string {
	return palette.Fg(style.TextMuted, PadRight(key, keyWidth)) + " " + palette.Fg(style.Text, value)
}

// PadRight is s padded with spaces to width cells; a longer s stays.
func PadRight(s string, width int) string {
	return s + strings.Repeat(" ", max(0, width-ansi.StringWidth(s)))
}

// PadLeft is s right aligned in width cells.
func PadLeft(s string, width int) string {
	return strings.Repeat(" ", max(0, width-ansi.StringWidth(s))) + s
}

// Cut is s cut to width cells with an ellipsis.
func Cut(s string, width int) string { return truncate.End(s, width) }

// Wrap lays s out at word boundaries, at most width cells per row, painted in token.
func Wrap(palette style.Palette, token style.Token, s string, width int) []string {
	rows := strings.Split(ansi.Wrap(strings.TrimSpace(s), max(width, 1), ""), "\n")

	for i, row := range rows {
		rows[i] = palette.Fg(token, row)
	}

	return rows
}

// Fields is a label column and a wrapped value.
func Fields(palette style.Palette, label, value string, labelWidth, width int, color style.Token) []string {
	room := max(width-labelWidth-1, 1)
	lines := strings.Split(ansi.Wordwrap(value, room, ""), "\n")
	out := make([]string, 0, len(lines))

	for i, line := range lines {
		key := ""
		if i == 0 {
			key = label
		}

		out = append(out, palette.Fg(style.TextMuted, PadRight(key, labelWidth))+" "+
			palette.Fg(color, ansi.Truncate(line, room, style.Ellipsis)))
	}

	return out
}

// PaneText is the text width of a [Pane] in a frame.
func PaneText(width, gutter int) int {
	const scrollCells = 2 // the scroll bar and a blank column before it

	return max(1, width-BorderCells-gutter*2-scrollCells)
}
