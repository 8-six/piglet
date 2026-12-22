// Package hints renders `key action` hint rows with bubbles' key.Binding and help.Model, coloured from Crush's theme
// palette so every overlay and the footer share one layout.
package hints

import (
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/style"
)

const keyEsc = "esc"

// Item is one key binding for display, such as `enter choose`.
type Item struct {
	Key  string
	Desc string
}

// Width is the cells `key desc` takes.
func (i Item) Width() int { return ansi.StringWidth(i.Key + " " + i.Desc) }

// Render draws items through help.Model with Crush's colours, keys bold in TextMuted and descriptions in TextMuted.
// The caller keeps the items that fit.
func Render(palette style.Palette, items []Item) string {
	return RenderTokens(palette, items, nil)
}

// RenderTokens draws items with optional per-item key colours; empty tokens keep TextMuted. Adjacent items with the
// same key colour share one help.Model row and groups join with the usual bullet separator.
func RenderTokens(palette style.Palette, items []Item, tokens []style.Token) string {
	if len(items) == 0 {
		return ""
	}

	var out []string

	for start := 0; start < len(items); {
		token := tokenAt(tokens, start)

		end := start + 1
		for end < len(items) && tokenAt(tokens, end) == token {
			end++
		}

		out = append(out, renderGroup(palette, items[start:end], token))
		start = end
	}

	return strings.Join(out, " "+style.TokenStyle(palette, style.TextSubtle, false).Render(style.Bullet)+" ")
}

func tokenAt(tokens []style.Token, i int) style.Token {
	if i < len(tokens) {
		return tokens[i]
	}

	return ""
}

func renderGroup(palette style.Palette, items []Item, token style.Token) string {
	model := help.New()
	model.ShortSeparator = " " + style.Bullet + " "
	model.Styles = styles(palette)

	if token != "" {
		model.Styles.ShortKey = style.TokenStyle(palette, token, true)
	}

	bindings := make([]key.Binding, 0, len(items))

	for _, item := range items {
		bindings = append(bindings, key.NewBinding(
			key.WithKeys(item.Key),
			key.WithHelp(item.Key, item.Desc),
		))
	}

	return model.ShortHelpView(bindings)
}

// Separator paints the ` · ` fact separator in the subtle decoration colour.
func Separator(palette style.Palette) string {
	return " " + palette.Fg(style.TextSubtle, style.DetailSeparator) + " "
}

func styles(palette style.Palette) help.Styles {
	base := help.New().Styles
	base.ShortKey = style.TokenStyle(palette, style.TextMuted, true)
	base.ShortDesc = style.TokenStyle(palette, style.TextMuted, false)
	base.ShortSeparator = style.TokenStyle(palette, style.TextSubtle, false)
	base.FullKey = base.ShortKey
	base.FullDesc = base.ShortDesc
	base.FullSeparator = base.ShortSeparator
	base.Ellipsis = base.ShortSeparator

	return base
}

// Fit selects the leading items that fit in width cells with ` • ` separators. When keepEsc is true and an `esc`
// binding was dropped it is moved to the front and the selection is recomputed, so close/back stays visible.
//
//nolint:revive // keepEsc preserves the close key
func Fit(items []Item, width int, keepEsc bool) []Item {
	sep := ansi.StringWidth(" " + style.Bullet + " ")
	chosen := selectItems(items, width, sep)

	if keepEsc && droppedEsc(items, chosen) {
		reordered := make([]Item, 0, len(items))

		for _, item := range items {
			if item.Key == keyEsc {
				reordered = append(reordered, item)
			}
		}

		for _, item := range items {
			if item.Key != keyEsc {
				reordered = append(reordered, item)
			}
		}

		chosen = selectItems(reordered, width, sep)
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

func droppedEsc(items, chosen []Item) bool {
	hasEsc := false

	for _, item := range items {
		if item.Key == keyEsc {
			hasEsc = true
		}
	}

	if !hasEsc {
		return false
	}

	for _, item := range chosen {
		if item.Key == keyEsc {
			return false
		}
	}

	return true
}

// Plain strips ANSI from rendered hints, for tests.
func Plain(rendered string) string { return ansi.Strip(rendered) }

// Join joins already painted strings with a separator, skipping empties.
func Join(sep string, parts ...string) string {
	kept := make([]string, 0, len(parts))

	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}

	return strings.Join(kept, sep)
}
