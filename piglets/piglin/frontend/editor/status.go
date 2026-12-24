package editor

import (
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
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

// StatusItems splits extension statuses into items.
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

// StatusRow paints extension statuses as long as they fit in width cells.
func StatusRow(palette style.Palette, width int, statuses []string) string {
	var out strings.Builder

	room := width

	for _, item := range StatusItems(statuses) {
		text := strings.TrimSpace(item.Key + " " + item.Value)
		gap := ""

		if out.Len() > 0 {
			gap = " " + style.DetailSeparator + " "
		}

		if room -= ansi.StringWidth(gap + text); room < 0 {
			break
		}

		// Writes to a [strings.Builder] cannot fail.
		_, _ = out.WriteString(palette.Fg(style.TextSubtle, gap) + palette.Fg(style.TextMuted, text))
	}

	return out.String()
}
