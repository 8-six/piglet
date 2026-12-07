package editor

import (
	"cmp"
	"slices"
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

// State is what the agent is doing, which changes the placeholder and the hints.
type State int

// The states of the editor: Drafting is an idle editor that holds text, where ctrl+d does not quit.
const (
	Ready State = iota
	Working
	Drafting
)

// Hint is one key and what it does. Rank orders what is kept when the row is narrow: lower ranks stay longest.
type Hint struct {
	Key, Desc string
	Rank      int
}

// Hints are the keys the help row lists, in the order it shows them; a narrow row keeps them by Rank.
func Hints(state State) []Hint {
	hints := []Hint{
		{"enter", "send", 0}, {"ctrl+j", "newline", 2}, {"ctrl+p", "commands", 2}, {"?", "keys", 1}, {"ctrl+c", "clear", 3},
	}
	if state == Ready {
		hints = append(hints, Hint{"ctrl+d", "quit", 4})
	}

	if state == Working {
		hints = append([]Hint{{"esc", "cancel", 0}}, hints...)
	}

	return hints
}

// fitHints marks which hints fit in room cells next to the parts already shown, keeping lower ranks first.
func fitHints(hints []Hint, room int, shown int, sepWidth int) []bool {
	order := make([]int, len(hints))
	for i := range order {
		order[i] = i
	}

	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(hints[a].Rank, hints[b].Rank) })

	keep := make([]bool, len(hints))
	used := 0

	for _, i := range order {
		need := ansi.StringWidth(hints[i].Key + " " + hints[i].Desc)
		if shown > 0 || used > 0 {
			need += sepWidth
		}

		if used+need > room {
			continue
		}

		keep[i] = true
		used += need
	}

	return keep
}

// Item is a status split into a bold key and a dim value.
type Item struct{ Key, Value string }

// StatusItems turns extension statuses into items: a middle dot and a bullet split a status, and the first word of each
// part is its key. Leading icons are dropped; an icon between words (a reset marker) becomes style.DetailSeparator so
// the numbers stay apart.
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

// HelpRow paints the row under the editor: status items, then the hints that fit, joined by "•". width is the chat
// column; whatever does not fit is dropped from the end.
func HelpRow(palette style.Palette, width int, statuses []string, state State) string {
	sep := " " + palette.Fg(style.Separator, style.Bullet) + " "
	sepWidth := ansi.StringWidth(" " + style.Bullet + " ")

	var parts []string

	used := 0

	add := func(plain, painted string) bool {
		need := ansi.StringWidth(plain)
		if len(parts) > 0 {
			need += sepWidth
		}

		if used+need > width {
			return false
		}

		parts = append(parts, painted)
		used += need

		return true
	}

	for _, item := range StatusItems(statuses) {
		painted := palette.Bold(style.FgMoreSubtle, item.Key)
		if item.Value != "" {
			painted += " " + palette.Fg(style.FgMostSubtle, item.Value)
		}

		if !add(strings.TrimSpace(item.Key+" "+item.Value), painted) {
			return strings.Join(parts, sep)
		}
	}

	hints := Hints(state)
	keep := fitHints(hints, width-used, len(parts), sepWidth)

	for i, hint := range hints {
		if !keep[i] {
			continue
		}

		painted := palette.Fg(style.FgMoreSubtle, hint.Key) + " " + palette.Fg(style.FgMostSubtle, hint.Desc)
		add(hint.Key+" "+hint.Desc, painted)
	}

	return strings.Join(parts, sep)
}
