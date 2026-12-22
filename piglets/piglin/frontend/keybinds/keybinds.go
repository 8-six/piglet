// Package keybinds is the Keybinds overlay and the table of keys behind it.
package keybinds

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/keys"
	"github.com/8-six/piglin/frontend/style"
)

const (
	viewPad = 1 // cells between the border and the text
)

// View is the keybinds overlay: [Bindings] as a key and a description column under category headers, scrolled.
type View struct {
	dialog.Pane
}

// Open scrolls the overlay to the top.
func (v *View) Open() { *v = View{} }

//nolint:gochecknoglobals // fixed hints
var viewHints = []dialog.Hint{dialog.HintScroll, dialog.HintPages, dialog.HintClose}

// Render draws the overlay of bindings centred in area.
func (v *View) Render(palette style.Palette, area dialog.Area, bindings []Binding) dialog.Block {
	width, height := dialog.Size(area)
	text := dialog.PaneText(width, viewPad)
	content := Lines(palette, bindings, text)

	v.Fit(len(content), height)
	v.Scroll(0)

	parts := v.Visible(palette, content, text, viewPad)

	lines := dialog.Render(palette, width, dialog.Frame{
		Title: "Keybinds", Meta: dialog.ScrollInfo(palette, v.Offset(), v.Rows(), v.Total()), Parts: parts,
		Help: dialog.HelpLine(palette, viewHints, width-dialog.BorderCells),
	})
	x, y := dialog.Place("", area, width, len(lines))

	return dialog.Block{Lines: lines, X: x, Y: y}
}

const (
	minKeyWidth = 6
	keyGap      = 2
	maxKeyFrac  = 2 // the key column is at most 1/2 of the width
)

// Lines lays the bindings out as a table.
func Lines(palette style.Palette, bindings []Binding, width int) []string {
	keyWidth := minKeyWidth

	for _, b := range bindings {
		keyWidth = max(keyWidth, ansi.StringWidth(b.Keys))
	}

	keyWidth = min(keyWidth, max(minKeyWidth, width/maxKeyFrac))

	var out []string

	for _, g := range groupByCategory(bindings) {
		out = append(out, dialog.PadTo(dialog.SectionHeader(palette, g.name, width), width))

		for _, b := range g.bindings {
			key := ansi.Truncate(b.Keys, keyWidth, style.Ellipsis)
			pad := strings.Repeat(" ", keyWidth-ansi.StringWidth(key)+keyGap)
			desc := ansi.Truncate(b.Desc, max(0, width-keyWidth-keyGap), style.Ellipsis)

			out = append(out, dialog.PadTo(palette.Bold(style.Accent, key)+pad+palette.Fg(style.TextMuted, desc), width))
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

// Opens reports ctrl+/, or "?" in an empty composer.
func Opens(input string, composerEmpty bool) bool {
	k, ok := keys.Parse(input)
	if !ok || k.Release {
		return false
	}

	return k.Char("/") || (composerEmpty && k.Plain() && k.Text == "?")
}

// OpensCommands reports whether input is ctrl+p, which opens the commands overlay in place of PiG's next-model key.
func OpensCommands(input string) bool {
	k, ok := keys.Parse(input)

	return ok && !k.Release && k.Char("p") && !k.Shift
}

// OpensSettings reports whether input is ctrl+, (kitty keyboard protocol), which opens the tabbed settings dialog.
func OpensSettings(input string) bool {
	k, ok := keys.Parse(input)

	return ok && !k.Release && k.Char(",") && !k.Shift
}

// OpensModel reports ctrl+l.
func OpensModel(input string) bool {
	k, ok := keys.Parse(input)

	return ok && !k.Release && k.Char("l") && !k.Shift
}

// OpensSessions reports ctrl+shift+j (kitty protocol only).
func OpensSessions(input string) bool { return chord(input, "j") }

// OpensContext reports ctrl+shift+c (kitty protocol only).
func OpensContext(input string) bool {
	return chord(input, "c")
}

// OpensAgents reports ctrl+shift+a.
func OpensAgents(input string) bool {
	return chord(input, "a")
}

// OpensQuota reports ctrl+shift+u.
func OpensQuota(input string) bool {
	return chord(input, "u")
}

// OpensPruned reports ctrl+shift+r.
func OpensPruned(input string) bool { return chord(input, "r") }

// OpensTodo reports ctrl+shift+t.
func OpensTodo(input string) bool { return chord(input, "t") }

// CyclesMode reports shift+tab, which cycles agent modes.
func CyclesMode(input string) bool {
	k, ok := keys.Parse(input)

	return ok && !k.Release && k.Name == keys.Tab && k.Shift && !k.Ctrl && !k.Alt
}

// Backgrounds reports ctrl+b, taken only while a subagent runs.
func Backgrounds(input string) bool {
	k, ok := keys.Parse(input)

	return ok && !k.Release && k.Ctrl && !k.Shift && !k.Alt && strings.EqualFold(k.Text, "b")
}

// chord reports whether input is ctrl+shift and letter, pressed rather than released.
func chord(input, letter string) bool {
	k, ok := keys.Parse(input)

	return ok && !k.Release && k.Ctrl && k.Shift && !k.Alt && strings.EqualFold(k.Text, letter)
}
