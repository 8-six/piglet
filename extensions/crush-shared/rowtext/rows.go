package rowtext

import (
	"strings"
	"unicode/utf8"
)

// Heading is a label followed by a rule that fills the rest of width.
func Heading(p Paint, label string, width int) string {
	rule := strings.Repeat(GlyphRule, max(width-utf8.RuneCountInString(label)-1, 0))

	return p.Do(TokenDim, label) + " " + p.Do(TokenBorder, rule)
}

// Pair puts left and right on one row, right-aligned in width; at least one space separates them.
func Pair(left, right string, width int) string {
	gap := width - Visible(left) - Visible(right)

	return left + strings.Repeat(" ", max(gap, 1)) + right
}

// Visible is the cell count of s without its colour codes.
func Visible(s string) int {
	n, inEscape := 0, false

	for _, r := range s {
		switch {
		case r == '\x1b':
			inEscape = true
		case inEscape:
			inEscape = r != 'm'
		default:
			n++
		}
	}

	return n
}

// Wrap breaks line at spaces into rows of at most width cells; a longer word is cut. An empty line is one empty row.
func Wrap(line string, width int) []string {
	width = max(width, 1)

	var rows []string

	current := ""

	for word := range strings.FieldsSeq(line) {
		for utf8.RuneCountInString(word) > width {
			cut := []rune(word)
			rows, word = append(rows, string(cut[:width])), string(cut[width:])
		}

		switch {
		case current == "":
			current = word
		case utf8.RuneCountInString(current)+1+utf8.RuneCountInString(word) <= width:
			current += " " + word
		default:
			rows, current = append(rows, current), word
		}
	}

	if current != "" || len(rows) == 0 {
		rows = append(rows, current)
	}

	return rows
}

// Cut shortens text to width runes, ending in an ellipsis when it was cut.
func Cut(text string, width int) string {
	r := []rune(text)
	if len(r) <= width {
		return text
	}

	return string(r[:max(width-1, 0)]) + GlyphEllipsis
}
