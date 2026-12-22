// Package keybinds is the Keybinds overlay and the table of keys behind it.
package keybinds

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/editor"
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

// Render draws the overlay centred in area.
func (v *View) Render(palette style.Palette, area dialog.Area) dialog.Block {
	width, height := dialog.Size(area)
	text := dialog.PaneText(width, viewPad)
	content := Lines(palette, Bindings, text)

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

// Binding is one line of the keybinds overlay: what is pressed and what it does.
type Binding struct {
	Category string
	Keys     string
	Desc     string
	ID       string
	Name     keys.Name     // the overlay key this line documents, zero for none
	Action   editor.Action // the editing action this line documents, zero for none
}

// The categories of Bindings, in display order.
const (
	CategoryOverlays = "Overlays"
	CategoryEditing  = "Editing"
	CategoryChat     = "Chat"
	CategoryDialogs  = "Dialogs"
	CategoryMouse    = "Mouse"
	CategorySession  = "Session"
)

// The IDs of the bindings that open something, which the commands overlay quotes.
const (
	BindCommands = "commands"
	BindModel    = "model"
	BindSettings = "settings"
	BindSessions = "sessions"
	BindContext  = "context"
	BindQuota    = "quota"

	BindAgents   = "agents"
	BindPruned   = "pruned"
	BindTodo     = "todo"
	BindKeybinds = "keybinds"
)

// Bindings is the table of keys and mouse gestures.
var Bindings = []Binding{ //nolint:gochecknoglobals // keybinding table
	{Category: CategoryOverlays, Keys: "ctrl+p", Desc: "commands", ID: BindCommands},
	{Category: CategoryOverlays, Keys: "ctrl+l", Desc: "model", ID: BindModel},
	{Category: CategoryOverlays, Keys: "ctrl+,", Desc: "Piglin settings", ID: BindSettings},
	{Category: CategoryOverlays, Keys: "shift+tab or alt+a", Desc: "next agent mode"},
	{Category: CategoryOverlays, Keys: "ctrl+b", Desc: "send the running subagent to the background"},
	{
		Category: CategoryOverlays, Keys: "ctrl+shift+j",
		Desc: "sessions", ID: BindSessions,
	},
	{Category: CategoryOverlays, Keys: "ctrl+shift+c", Desc: "context", ID: BindContext},
	{Category: CategoryOverlays, Keys: "ctrl+shift+u", Desc: "quota", ID: BindQuota},
	{Category: CategoryOverlays, Keys: "ctrl+shift+a", Desc: "agents", ID: BindAgents},
	{Category: CategoryOverlays, Keys: "ctrl+shift+r", Desc: "pruned results", ID: BindPruned},
	{Category: CategoryOverlays, Keys: "ctrl+shift+t", Desc: "to-do list", ID: BindTodo},
	{Category: CategoryOverlays, Keys: "ctrl+shift+b", Desc: "send the bash command to the background"},
	{Category: CategoryOverlays, Keys: "? or ctrl+/", Desc: "keybinds", ID: BindKeybinds},

	{Category: CategoryEditing, Keys: "ctrl+j or shift+enter", Desc: "newline"},
	{Category: CategoryEditing, Keys: style.ArrowLeft + "/" + style.Arrow, Desc: "move the cursor"},
	{Category: CategoryEditing, Keys: "alt+" + style.ArrowLeft + "/" + style.Arrow, Desc: "word left / right"},
	{Category: CategoryEditing, Keys: "shift+" + style.ArrowLeft + "/" + style.Arrow, Desc: "select text"},
	{Category: CategoryEditing, Keys: "ctrl+a / ctrl+e", Desc: "start / end of line"},
	{
		Category: CategoryEditing, Keys: "ctrl+home",
		Desc: "start of text, or chat top when empty", Action: editor.DocStart,
	},
	{
		Category: CategoryEditing, Keys: "ctrl+end",
		Desc: "end of text, or chat bottom when empty", Action: editor.DocEnd,
	},
	{Category: CategoryEditing, Keys: "ctrl+u / ctrl+k", Desc: "cut to start / end of line"},
	{
		Category: CategoryEditing, Keys: "ctrl+w or ctrl+backspace",
		Desc: "delete word back", Action: editor.DeleteWordBack,
	},
	{
		Category: CategoryEditing, Keys: "alt+d or ctrl+delete", Desc: "delete word forward",
		Action: editor.DeleteWordForward,
	},
	{
		Category: CategoryEditing, Keys: "ctrl+z",
		Desc: "undo (kitty; elsewhere it suspends)", Action: editor.Undo,
	},
	{Category: CategoryEditing, Keys: "ctrl+shift+z", Desc: "redo (kitty only)", Action: editor.Redo},

	{Category: CategoryChat, Keys: dialog.KeyPages, Desc: "scroll the chat"},
	{Category: CategoryChat, Keys: "ctrl+home/end", Desc: "chat top / bottom (empty composer)"},
	{Category: CategoryChat, Keys: "space", Desc: "expand the clicked card (empty composer)"},

	{Category: CategoryDialogs, Keys: style.ArrowUp + "/" + style.ArrowDown, Desc: "move in lists", Name: keys.Up},
	{Category: CategoryDialogs, Keys: dialog.KeyPages, Desc: "page lists and viewers", Name: keys.PageUp},
	{Category: CategoryDialogs, Keys: "home/end", Desc: "first / last row", Name: keys.Home},
	{Category: CategoryDialogs, Keys: style.ArrowLeft + "/" + style.Arrow, Desc: "change value", Name: keys.Left},
	{Category: CategoryDialogs, Keys: "tab / shift+tab", Desc: "next / previous tab"},
	{Category: CategoryDialogs, Keys: "space", Desc: "toggle a boolean setting"},
	{Category: CategoryDialogs, Keys: "enter", Desc: "edit a setting"},
	{Category: CategoryDialogs, Keys: "ctrl+r", Desc: "reset a setting to default"},
	{Category: CategoryDialogs, Keys: "j/k", Desc: "scroll viewers"},
	{Category: CategoryDialogs, Keys: "m / x", Desc: "switch mode / stop a run (Agents)"},
	{Category: CategoryDialogs, Keys: "p or alt+p", Desc: "pin the model (alt+p while filtering)"},
	{Category: CategoryDialogs, Keys: "type", Desc: "filter the list"},
	{Category: CategoryDialogs, Keys: dialog.KeyEnter, Desc: dialog.DescChoose, Name: keys.Enter},
	{Category: CategoryDialogs, Keys: "esc or q", Desc: dialog.DescClose, Name: keys.Escape},

	{Category: CategoryMouse, Keys: "click", Desc: "open, select, expand"},
	{Category: CategoryMouse, Keys: "double click", Desc: "select word, choose row"},
	{Category: CategoryMouse, Keys: "triple click", Desc: "select line"},
	{Category: CategoryMouse, Keys: "drag", Desc: "select and copy"},
	{Category: CategoryMouse, Keys: "wheel", Desc: "scroll chat, lists"},
	{Category: CategoryMouse, Keys: "click star", Desc: "pin or unpin the model"},
	{Category: CategoryMouse, Keys: "click context", Desc: "open the context overlay"},
	{Category: CategoryMouse, Keys: "click model / thinking", Desc: "switch model / reasoning effort"},
	{Category: CategoryMouse, Keys: "click card", Desc: "expand tool card"},

	{Category: CategorySession, Keys: dialog.KeyEnter, Desc: "send"},
	{Category: CategorySession, Keys: "esc", Desc: "cancel the agent"},
	{Category: CategorySession, Keys: "ctrl+c", Desc: "clear the editor"},
	{Category: CategorySession, Keys: "ctrl+d", Desc: "quit (empty editor)"},
	{Category: CategorySession, Keys: "ctrl+z", Desc: "suspend (undo in kitty)"},
}

// KeysOf is the keys of the binding with the ID, "" for none.
func KeysOf(id string) string {
	if id == "" {
		return "" // a command with no key must not borrow the first line that has no id
	}

	for _, b := range Bindings {
		if b.ID == id {
			return b.Keys
		}
	}

	return ""
}
