package dialog

import (
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

const (
	keyEsc    = "esc"
	keyEnter  = "enter"
	keyArrows = "↑/↓"
	keyPages  = "pgup/pgdn"

	descClose  = "close"
	descScroll = "scroll"
	descChoose = "choose"
)

// Hint is one key and what it does.
type Hint struct{ Key, Desc string }

// HelpLine packs the hints that fit into width cells, one cell of padding on each side, joined by "•". When esc does
// not fit after the others it goes first, because the way out matters more.
func HelpLine(palette style.Palette, hints []Hint, width int) string {
	line, keptEsc := pack(palette, hints, width)
	if keptEsc {
		return line
	}

	for i, hint := range hints {
		if hint.Key == keyEsc {
			reordered := append([]Hint{hint}, append(append([]Hint{}, hints[:i]...), hints[i+1:]...)...)
			line, _ = pack(palette, reordered, width)

			break
		}
	}

	return line
}

// pack reports whether esc is in the result, true when there is no esc to keep.
func pack(palette style.Palette, hints []Hint, width int) (line string, keptEsc bool) {
	room := max(0, width-padCells)
	sep := " " + style.Bullet + " "
	used := 0

	var parts []string

	for _, hint := range hints {
		need := ansi.StringWidth(hint.Key + " " + hint.Desc)
		if len(parts) > 0 {
			need += ansi.StringWidth(sep)
		}

		if used+need > room {
			break
		}

		parts = append(parts, palette.Fg(style.FgMoreSubtle, hint.Key)+" "+palette.Fg(style.FgMostSubtle, hint.Desc))
		used += need
	}

	dropped := hints[len(parts):]
	keptEsc = !slices.ContainsFunc(dropped, func(h Hint) bool { return h.Key == keyEsc })

	return " " + strings.Join(parts, " "+palette.Fg(style.Separator, style.Bullet)+" "), keptEsc
}
