package sidebar

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

const percentOf = 100

// blockState is how a SPEED or CACHE block draws: its details open, the pointer over its header, the card layout.
type blockState struct{ open, hover, card, guess bool }

// head is a block's header, shifted in colour while the pointer is over it.
func head(p style.Palette, title string, st blockState) string {
	if st.hover {
		return "\x1b[1m" + p.FgHover(style.Primary, title) + "\x1b[22m"
	}

	return p.Bold(style.Primary, title)
}

func pair(p style.Palette, name, value string) string {
	return p.Fg(style.FgMoreSubtle, name) + " " + p.Fg(style.FgSubtle, value)
}

// sideBySide puts two blocks in columns, the left one padded to width cells.
func sideBySide(left, right []string, width int) []string {
	rows := make([]string, max(len(left), len(right)))

	for i := range rows {
		var l, r string
		if i < len(left) {
			l = left[i]
		}

		if i < len(right) {
			r = right[i]
		}

		pad := max(0, width-ansi.StringWidth(l))
		rows[i] = l + strings.Repeat(" ", pad+columnGap) + r
	}

	return rows
}
