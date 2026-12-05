package layout

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

const (
	wordmark = "PIG"
	spacing  = 3 // the spaces around the fill and before the details
)

// Header draws the compact header in width cells: the wordmark, a fill of diagonals, then the details joined by
// bullets. The details give way before the wordmark does.
func Header(palette style.Palette, width int, details []string) string {
	if width <= 0 {
		return ""
	}

	mark := palette.Bold(style.Primary, wordmark)
	if width <= len(wordmark)+1 {
		return ansi.Truncate(mark, width, "")
	}

	sep := " " + palette.Fg(style.FgMoreSubtle, style.Bullet) + " "
	text := ansi.Truncate(strings.Join(details, sep), max(0, width-len(wordmark)-spacing), style.Ellipsis)
	fill := width - len(wordmark) - spacing + 1 - ansi.StringWidth(text)

	if text == "" {
		return mark + " " + palette.Fg(style.Separator, strings.Repeat(style.Diagonal, max(0, width-len(wordmark)-1)))
	}

	return mark + " " + palette.Fg(style.Separator, strings.Repeat(style.Diagonal, max(0, fill))) + " " + text
}
