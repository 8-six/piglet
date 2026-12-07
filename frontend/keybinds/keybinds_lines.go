package keybinds

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

const (
	minKeyWidth = 6
	keyGap      = 2
	maxKeyFrac  = 2 // the key column is at most 1/2 of the width
)

// Lines lays the bindings out in width cells as one table: a header for each category, then a key column in the accent
// colour and a description column. Every row is exactly width cells wide.
func Lines(palette style.Palette, bindings []Binding, width int) []string {
	keyWidth := minKeyWidth

	for _, b := range bindings {
		keyWidth = max(keyWidth, ansi.StringWidth(b.Keys))
	}

	keyWidth = min(keyWidth, max(minKeyWidth, width/maxKeyFrac))

	var out []string

	for _, g := range groupByCategory(bindings) {
		head := g.name + " "
		out = append(out, dialog.PadTo(palette.Bold(style.FgBase, head)+
			palette.Fg(style.Separator, strings.Repeat(style.SectionSeparator, max(0, width-ansi.StringWidth(head)))), width))

		for _, b := range g.bindings {
			key := ansi.Truncate(b.Keys, keyWidth, style.Ellipsis)
			pad := strings.Repeat(" ", keyWidth-ansi.StringWidth(key)+keyGap)
			desc := ansi.Truncate(b.Desc, max(0, width-keyWidth-keyGap), style.Ellipsis)

			out = append(out, dialog.PadTo(palette.Bold(style.Primary, key)+pad+palette.Fg(style.FgSubtle, desc), width))
		}

		out = append(out, dialog.PadTo("", width))
	}

	return out
}

type group struct {
	name     string
	bindings []Binding
}

// groupByCategory keeps the order of first appearance.
func groupByCategory(bindings []Binding) []group {
	var groups []group

	for _, b := range bindings {
		found := false

		for i := range groups {
			if groups[i].name == b.Category {
				groups[i].bindings = append(groups[i].bindings, b)
				found = true

				break
			}
		}

		if !found {
			groups = append(groups, group{name: b.Category, bindings: []Binding{b}})
		}
	}

	return groups
}
