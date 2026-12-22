package dialog

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/style"
	"github.com/8-six/truffle/frontend/truncate"
)

// HighlightRow paints a selectable row using the shared list selection and hover styles.
func HighlightRow(palette style.Palette, row string, width int, focused, hovered bool) string { //nolint:revive
	row = PadRight(row, width)
	if focused {
		plain := ansi.Strip(row)
		if plain == "" {
			return palette.Fill(style.SelBg, style.SelFg, style.ListCursor)
		}

		return palette.Fill(style.SelBg, style.SelFg, style.ListCursor+plain[1:])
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

// leaderCells is the least room a dot leader takes between a label and its value: a space, a dot and a space.
const leaderCells = 3

// ValueLines lays a label and value in width cells. When the value fits, the label sits on the left, the value on the
// right edge, and dim dots fill the gap. When it does not, the row wraps under the label: the first word(s) after the
// label and dots and the rest on full-width lines below its left edge. Every line is at most width cells.
func ValueLines(palette style.Palette, label, value string, width int, color style.Token) []string {
	if width <= 0 {
		return nil
	}

	labelWidth := ansi.StringWidth(label)
	valueWidth := ansi.StringWidth(value)

	// A space on both sides of the dots keeps the leader from running into the label or the value.
	if labelWidth+leaderCells+valueWidth <= width {
		dots := max(width-labelWidth-valueWidth-len("  "), 1) // the space on each side of the dots

		return []string{palette.Fg(style.FgMoreSubtle, label) + " " +
			palette.Fg(style.Separator, strings.Repeat(style.DetailSeparator, dots)) + " " + palette.Fg(color, value)}
	}

	const firstLeader = leaderCells // a space after the label, at least one dot and a space

	firstWidth := width - labelWidth - firstLeader

	head, rest := splitFirstWord(value, firstWidth)
	if firstWidth < 1 || head == "" {
		label = ansi.Truncate(label, width, style.Ellipsis)
		lines := []string{palette.Fg(style.FgMoreSubtle, label)}

		for line := range strings.SplitSeq(ansi.Wrap(value, width, ""), "\n") {
			lines = append(lines, palette.Fg(color, line))
		}

		return lines
	}

	dots := max(width-labelWidth-2-ansi.StringWidth(head), 1)
	lines := []string{palette.Fg(style.FgMoreSubtle, label) + " " +
		palette.Fg(style.Separator, strings.Repeat(style.DetailSeparator, dots)) + " " + palette.Fg(color, head)}

	if rest != "" {
		for line := range strings.SplitSeq(ansi.Wrap(rest, width, ""), "\n") {
			lines = append(lines, palette.Fg(color, line))
		}
	}

	return lines
}

// splitFirstWord takes the longest leading words of value that fit in width cells and returns the rest.
func splitFirstWord(value string, width int) (head, rest string) {
	words := strings.Fields(value)

	used := 0
	n := 0

	for i, word := range words {
		need := ansi.StringWidth(word)
		if i > 0 {
			need++
		}

		if used+need > width {
			break
		}

		used += need
		n = i + 1
	}

	return strings.Join(words[:n], " "), strings.Join(words[n:], " ")
}

// Wrap lays s out at word boundaries, at most width cells per row, painted in token.
func Wrap(palette style.Palette, token style.Token, s string, width int) []string {
	rows := strings.Split(ansi.Wrap(strings.TrimSpace(s), max(width, 1), ""), "\n")

	for i, row := range rows {
		rows[i] = palette.Fg(token, row)
	}

	return rows
}

// Fields lays a label and a plain-text value as a detail row: the label dim in a column of labelWidth cells, the value
// after it, wrapped at spaces under its own first character so long values never push into the label column.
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

// PaneText is the width a [Pane]'s lines are laid out at in a frame width cells wide: the frame's border, a gutter of
// blanks on both sides and the scroll bar's column taken off, so the bar sits in the same column everywhere.
func PaneText(width, gutter int) int {
	const scrollCells = 1 // the scroll bar's column

	return max(1, width-BorderCells-gutter*2-scrollCells)
}
