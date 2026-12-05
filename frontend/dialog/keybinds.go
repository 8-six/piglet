package dialog

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/editor"
	"github.com/8-six/pig-crush/frontend/keys"
	"github.com/8-six/pig-crush/frontend/style"
)

// Binding is one line of the keybinds overlay: what is pressed and what it does. Name and Action tie a line to the
// overlay key or editing action it documents, so a test can tell the table covers every key the frontend handles.
type Binding struct {
	Category string
	Keys     string
	Desc     string
	Name     keys.Name     // the overlay key this line documents, zero for none
	Action   editor.Action // the editing action this line documents, zero for none
}

// The categories of Bindings, in display order.
const (
	CategoryEditing    = "Editing"
	CategoryNavigation = "Navigation"
	CategoryOverlays   = "Overlays"
	CategoryMouse      = "Mouse"
	CategorySession    = "Session"
)

// Bindings is the one table of keys and mouse gestures: the keybinds overlay draws it, and every key of Bind and every
// editor action has a line in it. PiG's own keys (ctrl+l, ctrl+c, esc, ctrl+z and the editor's) are static lines.
//
//nolint:gochecknoglobals // the keybinding table
var Bindings = []Binding{
	{Category: CategoryEditing, Keys: "ctrl+j", Desc: "newline"},
	{Category: CategoryEditing, Keys: "shift+enter", Desc: "newline"},
	{Category: CategoryEditing, Keys: "alt+←/→", Desc: "word left / right"},
	{Category: CategoryEditing, Keys: "shift+←/→", Desc: "select text"},
	{Category: CategoryEditing, Keys: "ctrl+backspace", Desc: "delete word back", Action: editor.DeleteWordBack},
	{Category: CategoryEditing, Keys: "ctrl+delete", Desc: "delete word forward", Action: editor.DeleteWordForward},
	{Category: CategoryEditing, Keys: "ctrl+home", Desc: "start of text", Action: editor.DocStart},
	{Category: CategoryEditing, Keys: "ctrl+end", Desc: "end of text", Action: editor.DocEnd},
	{Category: CategoryEditing, Keys: "ctrl+z", Desc: "undo", Action: editor.Undo},
	{Category: CategoryEditing, Keys: "ctrl+shift+z", Desc: "redo", Action: editor.Redo},

	{Category: CategoryNavigation, Keys: keyPages, Desc: "scroll chat, page lists", Name: keys.PageUp},
	{Category: CategoryNavigation, Keys: "ctrl+home/end", Desc: "chat top / bottom"},
	{Category: CategoryNavigation, Keys: "home/end", Desc: "first / last row", Name: keys.Home},
	{Category: CategoryNavigation, Keys: "↑/↓", Desc: "move in lists", Name: keys.Up},
	{Category: CategoryNavigation, Keys: "←/→", Desc: "change value", Name: keys.Left},
	{Category: CategoryNavigation, Keys: "tab", Desc: "next tab"},
	{Category: CategoryNavigation, Keys: "shift+tab", Desc: "previous tab"},

	{Category: CategoryOverlays, Keys: "ctrl+,", Desc: "settings"},
	{Category: CategoryOverlays, Keys: "ctrl+l", Desc: "model"},
	{Category: CategoryOverlays, Keys: "ctrl+shift+j", Desc: "sessions"},
	{Category: CategoryOverlays, Keys: "ctrl+shift+c", Desc: "context"},
	{Category: CategoryOverlays, Keys: "? or ctrl+/", Desc: "keybinds"},
	{Category: CategoryOverlays, Keys: keyEnter, Desc: descChoose, Name: keys.Enter},
	{Category: CategoryOverlays, Keys: "esc or q", Desc: descClose, Name: keys.Escape},

	{Category: CategoryMouse, Keys: "click", Desc: "open, select, expand"},
	{Category: CategoryMouse, Keys: "double click", Desc: "select word, choose row"},
	{Category: CategoryMouse, Keys: "triple click", Desc: "select line"},
	{Category: CategoryMouse, Keys: "drag", Desc: "select and copy"},
	{Category: CategoryMouse, Keys: "wheel", Desc: "scroll chat, sidebar, lists"},
	{Category: CategoryMouse, Keys: "click header", Desc: "fold sidebar section"},
	{Category: CategoryMouse, Keys: "click CONTEXT", Desc: "open the context overlay"},
	{Category: CategoryMouse, Keys: "click card", Desc: "expand tool card"},

	{Category: CategorySession, Keys: keyEnter, Desc: "send"},
	{Category: CategorySession, Keys: "esc", Desc: "cancel the agent"},
	{Category: CategorySession, Keys: "ctrl+c", Desc: "quit"},
	{Category: CategorySession, Keys: "ctrl+z", Desc: "suspend"},
}

const (
	keysMinTwoColumns = 52 // narrower text shows one column
	keysColumnGap     = 3
	keysPad           = 1
	keysBarCells      = 1
	keysMinKeys       = 6
)

// Documented reports whether the table has a line for the overlay key name.
func Documented(name keys.Name) bool {
	for _, b := range Bindings {
		if b.Name == name {
			return true
		}
	}

	return false
}

// KeysView is the keybinds overlay: Bindings in two columns by category, scrolled. The zero value is ready.
type KeysView struct {
	offset      int
	total, view int // measured by the last Render, so scrolling can clamp
}

// Open scrolls the overlay to the top.
func (v *KeysView) Open() { *v = KeysView{} }

// Scroll moves the content by delta rows.
func (v *KeysView) Scroll(delta int) {
	v.offset = min(max(v.offset+delta, 0), max(0, v.total-v.view))
}

// Page scrolls by whole pages; a negative count goes up.
func (v *KeysView) Page(pages int) { v.Scroll(pages * max(1, v.view-1)) }

// Top and Bottom jump to either end.
func (v *KeysView) Top() { v.offset = 0 }

// Bottom jumps to the last row.
func (v *KeysView) Bottom() { v.offset = max(0, v.total-v.view) }

//nolint:gochecknoglobals // fixed hints
var keysHints = []Hint{{keyArrows, descScroll}, {keyPages, "page"}, {keyEsc, descClose}}

// Render draws the overlay centred in the screen.
func (v *KeysView) Render(palette style.Palette, columns, rows int) Block {
	width, height := Size(columns, rows)
	text := max(1, width-borderCells-keysPad*2-keysBarCells)
	content := KeysLines(palette, Bindings, text)

	v.total, v.view = len(content), max(1, height-skillChrome)
	v.Scroll(0)

	bar := style.Scrollbar{Total: v.total, View: v.view, Offset: v.offset}.Cells(palette, false)
	parts := make([]string, 0, v.view)

	for i := range v.view {
		row := ""
		if v.offset+i < v.total {
			row = content[v.offset+i]
		}

		cell := " "
		if bar != nil {
			cell = bar[i]
		}

		parts = append(parts, strings.Repeat(" ", keysPad)+style.Scrollbar{}.Append(row, text, cell))
	}

	info := ""
	if v.total > v.view {
		info = palette.Fg(style.FgMostSubtle, strconv.Itoa((v.offset+v.view)*percent/v.total)+"%")
	}

	lines := Render(palette, width, Frame{
		Title:     "Keybinds",
		TitleInfo: info,
		Parts:     parts,
		Help:      HelpLine(palette, keysHints, width-borderCells),
	})
	x, y := Place("", columns, rows, width, len(lines))

	return Block{Lines: lines, X: x, Y: y}
}

// KeysLines lays the bindings out in width cells: categories split between two columns when width allows, one column
// otherwise. Every row is exactly width cells wide.
func KeysLines(palette style.Palette, bindings []Binding, width int) []string {
	groups := groupByCategory(bindings)

	if width < keysMinTwoColumns {
		out := make([]string, 0, len(bindings)+len(groups)*2)

		for _, g := range groups {
			out = append(out, categoryLines(palette, g, width)...)
		}

		return out
	}

	colWidth := (width - keysColumnGap) / 2 //nolint:mnd // two columns
	left, right := splitColumns(groups)

	var leftLines, rightLines []string

	for _, g := range left {
		leftLines = append(leftLines, categoryLines(palette, g, colWidth)...)
	}

	for _, g := range right {
		rightLines = append(rightLines, categoryLines(palette, g, colWidth)...)
	}

	out := make([]string, max(len(leftLines), len(rightLines)))

	for i := range out {
		l, r := "", ""
		if i < len(leftLines) {
			l = leftLines[i]
		}

		if i < len(rightLines) {
			r = rightLines[i]
		}

		out[i] = padTo(l, colWidth) + strings.Repeat(" ", keysColumnGap) + padTo(r, width-colWidth-keysColumnGap)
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

// splitColumns cuts the groups, in order, where the two columns come out closest in height; a group has its rows plus
// a header and a blank row after it.
func splitColumns(groups []group) (left, right []group) {
	total := 0
	for _, g := range groups {
		total += len(g.bindings) + 2 //nolint:mnd // header and spacer
	}

	used, cut := 0, 0

	for i, g := range groups {
		size := len(g.bindings) + 2 //nolint:mnd // header and spacer
		if used+size/2 > total/2 {
			break
		}

		used += size
		cut = i + 1
	}

	return groups[:cut], groups[cut:]
}

// categoryLines is the header, the rows and a blank row, each colWidth cells wide.
func categoryLines(palette style.Palette, g group, colWidth int) []string {
	keyWidth := keysMinKeys

	for _, b := range g.bindings {
		keyWidth = max(keyWidth, ansi.StringWidth(b.Keys))
	}

	keyWidth = min(keyWidth, max(keysMinKeys, colWidth/2)) //nolint:mnd // at most half the column

	head := g.name + " "
	out := []string{palette.Bold(style.FgBase, head) +
		palette.Fg(style.Separator, strings.Repeat(style.SectionSeparator, max(0, colWidth-ansi.StringWidth(head))))}

	for _, b := range g.bindings {
		key := ansi.Truncate(b.Keys, keyWidth, style.Ellipsis)
		pad := strings.Repeat(" ", keyWidth-ansi.StringWidth(key)+skillKeyGap)
		desc := ansi.Truncate(b.Desc, max(0, colWidth-keyWidth-skillKeyGap), style.Ellipsis)

		out = append(out, padTo(palette.Bold(style.Primary, key)+pad+palette.Fg(style.FgMostSubtle, desc), colWidth))
	}

	return append(out, padTo("", colWidth))
}

// OpensKeybinds reports whether input opens the overlay: ctrl+/ always, and a plain "?" while the composer is empty, so
// typing a question mark into text still types it. A legacy 0x1f is PiG's undo (ctrl+-) and never opens it.
func OpensKeybinds(input string, composerEmpty bool) bool {
	k, ok := keys.Parse(input)
	if !ok || k.Release {
		return false
	}

	return k.Char("/") || (composerEmpty && k.Plain() && k.Text == "?")
}

// OpensContext reports whether input is ctrl+shift+c, which toggles the Context overlay where the terminal sends it
// (kitty keyboard protocol); a legacy ctrl+c is PiG's and never opens it.
func OpensContext(input string) bool {
	k, ok := keys.Parse(input)

	return ok && !k.Release && k.Ctrl && k.Shift && !k.Alt && strings.EqualFold(k.Text, "c")
}
