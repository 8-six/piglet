// Package hints renders "key action" rows.
package hints

import (
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

const keyEsc = "esc"

// Item is one key binding for display, such as `enter choose`.
type Item struct {
	Key  string
	Desc string
}

// Width is the cells `key desc` takes.
func (i Item) Width() int { return ansi.StringWidth(i.Key + " " + i.Desc) }

// Render draws items: the key in bold, what it does muted.
func Render(p style.Palette, items []Item) string {
	parts := make([]string, len(items))
	for i, item := range items {
		parts[i] = p.Bold(style.Text, item.Key) + " " + p.Fg(style.TextMuted, item.Desc)
	}

	return strings.Join(parts, Separator(p))
}

// Separator paints the ` · ` fact separator in the subtle decoration colour.
func Separator(palette style.Palette) string {
	return " " + palette.Fg(style.TextSubtle, style.DetailSeparator) + " "
}

// Fit keeps the first items that fit whole, and with keepEsc the esc item after them.
//
//nolint:revive // keepEsc preserves the close key
func Fit(items []Item, width int, keepEsc bool) []Item {
	sep := ansi.StringWidth(" " + style.DetailSeparator + " ")
	chosen := selectItems(items, width, sep)

	if at := slices.IndexFunc(items, func(i Item) bool { return i.Key == keyEsc }); keepEsc && at >= len(chosen) {
		rest := slices.Delete(slices.Clone(items), at, at+1)
		chosen = append(selectItems(rest, width-items[at].Width()-sep, sep), items[at])
	}

	return chosen
}

func selectItems(items []Item, width, sep int) []Item {
	chosen := make([]Item, 0, len(items))
	used := 0

	for _, item := range items {
		need := item.Width()
		if len(chosen) > 0 {
			need += sep
		}

		if used+need > width {
			break
		}

		chosen = append(chosen, item)
		used += need
	}

	return chosen
}
