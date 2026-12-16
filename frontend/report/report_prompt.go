package report

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

// promptLines is the Prompts page: the system prompt, wrapped, blank lines kept.
func promptLines(palette style.Palette, text string, width int) []string {
	var rows []string

	for line := range strings.SplitSeq(text, "\n") {
		if line == "" {
			rows = append(rows, "")

			continue
		}

		for wrapped := range strings.SplitSeq(ansi.Wrap(line, max(width, 1), ""), "\n") {
			rows = append(rows, palette.Fg(style.FgBase, wrapped))
		}
	}

	return rows
}
