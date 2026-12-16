package dialog

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

// Wrap lays s out at word boundaries, at most width cells per row, painted in token. A word wider than width breaks
// across rows so no row is cut by the frame.
func Wrap(palette style.Palette, token style.Token, s string, width int) []string {
	rows := strings.Split(ansi.Wrap(strings.TrimSpace(s), max(width, 1), ""), "\n")

	for i, row := range rows {
		rows[i] = palette.Fg(token, row)
	}

	return rows
}
