package crushask

import (
	"strings"
	"unicode/utf8"

	"github.com/8-six/pig-crush/extensions/crush-shared/rowtext"
)

// hint is one footer pair: the key, then what it does.
type hint struct{ key, label string }

// footer draws the hints the way the frontend's shared dialog footer does: the key bold, its label dim, pairs joined by
// a dim bullet. A pair never splits; the pairs that do not fit go to the next row.
func footer(p paint, hints []hint, width int) []string {
	sep := " " + rowtext.GlyphBullet + " "

	var rows []string

	parts, used := make([]string, 0, len(hints)), 0

	for _, h := range hints {
		need := utf8.RuneCountInString(h.key + " " + h.label)
		if len(parts) > 0 && used+utf8.RuneCountInString(sep)+need > width {
			rows = append(rows, strings.Join(parts, p.fg(tokenBorder, sep)))
			parts, used = parts[:0:0], 0
		}

		if len(parts) > 0 {
			used += utf8.RuneCountInString(sep)
		}

		parts = append(parts, p.bold(tokenMuted, h.key)+" "+p.fg(tokenDim, h.label))
		used += need
	}

	if len(parts) > 0 {
		rows = append(rows, strings.Join(parts, p.fg(tokenBorder, sep)))
	}

	return rows
}

// enterKey is the enter key's footer name.
const enterKey = "enter"

// The hints several footers share.
func tabsHint() hint    { return hint{"←→", "tabs"} }
func dismissHint() hint { return hint{"esc", "dismiss"} }
