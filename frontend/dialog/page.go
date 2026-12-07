package dialog

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

// GlyphFocus is the focus marker of a list row.
const GlyphFocus = style.FocusMarker

// FocusMark is the focus glyph of the focused row, a lit one for the hovered row, or two spaces.
func FocusMark(palette style.Palette, focused, hovered bool) string {
	switch {
	case focused:
		return palette.Fg(style.Primary, GlyphFocus) + " "
	case hovered:
		return palette.FgHover(style.FgBase, GlyphFocus) + " "
	default:
		return "  "
	}
}

// HighlightRow paints a selectable row using the shared list selection and hover styles.
//
//nolint:revive // focus and hover are independent row states.
func HighlightRow(palette style.Palette, row string, width int, focused, hovered bool) string {
	row = PadRight(row, width)
	if focused {
		return palette.Fill(style.Primary, style.OnPrimary, ansi.Strip(row))
	}

	if hovered {
		return palette.FgHover(style.FgBase, ansi.Strip(row))
	}

	return row
}

// SectionHeader is "Title ─────" to width.
func SectionHeader(palette style.Palette, title string, width int) string {
	rule := strings.Repeat(style.SectionSeparator, max(0, width-ansi.StringWidth(title)-1))

	return palette.Bold(style.FgBase, title+" ") + palette.Fg(style.Separator, rule)
}

// KeyValue is a detail line: the key dim in a column of keyWidth cells, then the value.
func KeyValue(palette style.Palette, key, value string, keyWidth int) string {
	return palette.Fg(style.FgMoreSubtle, PadRight(key, keyWidth)) + " " + palette.Fg(style.FgBase, value)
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
func Cut(s string, width int) string { return ansi.Truncate(s, max(width, 0), style.Ellipsis) }

// ValueLine is a label on the left and a value on the right edge of width cells, the gap filled with dim dots. The
// value keeps its room and the label gives way first.
func ValueLine(palette style.Palette, label, value string, width int, color style.Token) string {
	value = ansi.Truncate(value, max(width-BorderCells, 0), style.Ellipsis)
	label = ansi.Truncate(label, max(width-ansi.StringWidth(value)-BorderCells, 0), style.Ellipsis)
	dots := max(width-ansi.StringWidth(label)-ansi.StringWidth(value)-1, 0)

	return palette.Fg(style.FgMoreSubtle, label) + " " +
		palette.Fg(style.Separator, strings.Repeat(style.DetailSeparator, dots)) + palette.Fg(color, value)
}
