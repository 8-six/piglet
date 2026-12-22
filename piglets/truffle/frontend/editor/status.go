package editor

import (
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/hints"
	"github.com/8-six/truffle/frontend/style"
)

// State is what the agent is doing and whether the composer holds text, which changes the placeholder.
type State int

// The states of the editor: Drafting adds text to the idle or working state, where ctrl+d does not quit.
const (
	Ready State = iota
	Working
	Drafting
	WorkingDrafting
)

// Item is a status split into a bold key and a dim value.
type Item struct{ Key, Value string }

// StatusItems turns extension statuses into items: a middle dot and a bullet split a status, and the first word of each
// part is its key.
func StatusItems(statuses []string) []Item {
	var items []Item

	for _, status := range statuses {
		clean := strings.Map(func(r rune) rune {
			if unicode.Is(unicode.So, r) || unicode.Is(unicode.Sk, r) {
				return '\x01'
			}

			return r
		}, ansi.Strip(status))

		for _, part := range strings.FieldsFunc(clean, func(r rune) bool {
			return string(r) == style.DetailSeparator || string(r) == style.Bullet
		}) {
			part = strings.Join(strings.Fields(strings.TrimLeft(part, "\x01 ")), " ")
			part = strings.Join(strings.Fields(strings.ReplaceAll(part, "\x01", " "+style.DetailSeparator+" ")), " ")

			key, value, _ := strings.Cut(part, " ")
			if key != "" {
				items = append(items, Item{Key: key, Value: value})
			}
		}
	}

	return items
}

// StatusRow paints extension status chips as long as they fit in width cells.
func StatusRow(palette style.Palette, width int, statuses []string) string {
	dot := hints.Separator(palette)
	dotWidth := ansi.StringWidth(" " + style.DetailSeparator + " ")

	var statusParts []string

	used := 0

	const (
		chipPad   = " "
		chipSides = 2
	)

	for _, item := range StatusItems(statuses) {
		plain := strings.TrimSpace(item.Key + " " + item.Value)
		need := ansi.StringWidth(plain) + chipSides*ansi.StringWidth(chipPad)

		if len(statusParts) > 0 {
			need += dotWidth
		}

		if used+need > width {
			break
		}

		painted := palette.Fill(style.Chip, style.OnPrimary, chipPad+plain+chipPad)

		statusParts = append(statusParts, painted)
		used += need
	}

	return strings.Join(statusParts, dot)
}
