// Package sidebar draws Crush's sidebar: logo, session title, working directory, model info and resource sections.
package sidebar

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/layout"
	"github.com/8-six/pig-crush/frontend/style"
)

const letterSpacing = 1

// letterforms are the three rows of each letter of the wordmark.
//
//nolint:gochecknoglobals // constant glyph art
var letterforms = [][3]string{
	{"█▀▀▀▄", "█▀▀▀ ", "▀    "}, // P
	{"▀█▀", " █ ", "▀▀▀"},       // I
	{"▄▀▀▀▀", "█  ▀█", " ▀▀▀▀"}, // G
}

// isSmall reports whether a sidebar of height rows gets the one-line logo.
func isSmall(height int) bool { return height < layout.CompactHeight }

// logoLines draws the wordmark in width cells: the one-line form for a short sidebar, the stacked form otherwise.
func logoLines(p style.Palette, width, height int, version string) []string {
	if isSmall(height) {
		return smallLogo(p, width)
	}

	return bigLogo(p, width, version)
}

func smallLogo(p style.Palette, width int) []string {
	mark := "\x1b[1m" + p.Gradient(style.Primary, style.Secondary, "PIG") + "\x1b[22m"

	return []string{ansi.Truncate(mark, width, ""), ""}
}

func bigLogo(p style.Palette, width int, version string) []string {
	var rows [3][]string

	for _, letter := range letterforms {
		for i, row := range letter {
			rows[i] = append(rows[i], row)
		}
	}

	word := make([]string, len(rows))
	for i, row := range rows {
		word[i] = strings.Join(row, strings.Repeat(" ", letterSpacing))
	}

	wordWidth := ansi.StringWidth(word[0])

	version = ansi.Truncate(version, wordWidth, style.Ellipsis)
	meta := strings.Repeat(" ", wordWidth-ansi.StringWidth(version)) + p.Fg(style.FgMoreSubtle, version)

	lines := make([]string, 0, len(word)+2) //nolint:mnd // meta row, letters, a blank row
	lines = append(lines, meta)

	for _, row := range word {
		lines = append(lines, p.Gradient(style.Primary, style.Secondary, row))
	}

	lines = append(lines, "")

	for i, line := range lines {
		lines[i] = ansi.Truncate(line, width, "")
	}

	return lines
}
