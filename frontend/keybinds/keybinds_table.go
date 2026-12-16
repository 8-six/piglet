package keybinds

import (
	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/editor"
	"github.com/8-six/pig-crush/frontend/keys"
	"github.com/8-six/pig-crush/frontend/style"
)

// Binding is one line of the keybinds overlay: what is pressed and what it does. Name and Action tie a line to the
// overlay key or editing action it documents, so a test can tell the table covers every key the frontend handles. ID
// names a line another screen quotes, such as the commands overlay showing the key of each command.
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

	BindCheckpoints = "checkpoints"
	BindAgents      = "agents"
	BindPruned      = "pruned"
	BindTodo        = "todo"
	BindKeybinds    = "keybinds"
)

// Bindings is the one table of keys and mouse gestures: the keybinds overlay draws it, and every key of Bind and every
// editor action has a line in it. PiG's own keys (ctrl+l, ctrl+c, esc, ctrl+z and the editor's) are static lines.
//
//nolint:gochecknoglobals // the keybinding table
var Bindings = []Binding{
	{Category: CategoryOverlays, Keys: "ctrl+p", Desc: "commands", ID: BindCommands},
	{Category: CategoryOverlays, Keys: "ctrl+l", Desc: "model", ID: BindModel},
	{Category: CategoryOverlays, Keys: "ctrl+,", Desc: "Crush settings (tabbed, Crush tab first)", ID: BindSettings},
	{Category: CategoryOverlays, Keys: "alt+a", Desc: "cycle the agent mode"},
	{
		Category: CategoryOverlays, Keys: "ctrl+shift+j",
		Desc: "session list (the frontend's own list, not /resume)", ID: BindSessions,
	},
	{Category: CategoryOverlays, Keys: "ctrl+shift+c", Desc: "context", ID: BindContext},
	{Category: CategoryOverlays, Keys: "ctrl+shift+u", Desc: "quota", ID: BindQuota},
	{Category: CategoryOverlays, Keys: "ctrl+shift+k", Desc: "checkpoints", ID: BindCheckpoints},
	{Category: CategoryOverlays, Keys: "ctrl+shift+a", Desc: "agents", ID: BindAgents},
	{Category: CategoryOverlays, Keys: "ctrl+shift+r", Desc: "pruned results", ID: BindPruned},
	{Category: CategoryOverlays, Keys: "ctrl+shift+t", Desc: "to-do list", ID: BindTodo},
	{Category: CategoryOverlays, Keys: "ctrl+shift+b", Desc: "move the running bash command to the background"},
	{Category: CategoryOverlays, Keys: "? or ctrl+/", Desc: "keybinds", ID: BindKeybinds},

	{Category: CategoryEditing, Keys: "ctrl+j or shift+enter", Desc: "newline"},
	{Category: CategoryEditing, Keys: style.ArrowLeft + "/" + style.Arrow, Desc: "move the cursor"},
	{Category: CategoryEditing, Keys: "alt+" + style.ArrowLeft + "/" + style.Arrow, Desc: "word left / right"},
	{Category: CategoryEditing, Keys: "shift+" + style.ArrowLeft + "/" + style.Arrow, Desc: "select text"},
	{Category: CategoryEditing, Keys: "ctrl+a / ctrl+e", Desc: "start / end of line"},
	{
		Category: CategoryEditing, Keys: "ctrl+home",
		Desc: "start of text (scrolls the chat when the composer is empty)", Action: editor.DocStart,
	},
	{
		Category: CategoryEditing, Keys: "ctrl+end",
		Desc: "end of text (scrolls the chat when the composer is empty)", Action: editor.DocEnd,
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
		Desc: "undo (kitty; a legacy terminal suspends instead)", Action: editor.Undo,
	},
	{Category: CategoryEditing, Keys: "ctrl+shift+z", Desc: "redo (kitty only)", Action: editor.Redo},

	{Category: CategoryChat, Keys: dialog.KeyPages, Desc: "scroll the chat"},
	{Category: CategoryChat, Keys: "ctrl+home/end", Desc: "chat top / bottom (empty composer; else the cursor)"},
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
	{Category: CategoryDialogs, Keys: "u / r / s", Desc: "undo / redo / restore in the Checkpoints overlay"},
	{Category: CategoryDialogs, Keys: "m / x", Desc: "switch mode / stop a run in the Agents overlay"},
	{Category: CategoryDialogs, Keys: "p or alt+p", Desc: "pin or unpin the model (alt+p while filtering)"},
	{Category: CategoryDialogs, Keys: "type", Desc: "filter the list"},
	{Category: CategoryDialogs, Keys: dialog.KeyEnter, Desc: dialog.DescChoose, Name: keys.Enter},
	{Category: CategoryDialogs, Keys: "esc or q", Desc: dialog.DescClose, Name: keys.Escape},

	{Category: CategoryMouse, Keys: "click", Desc: "open, select, expand"},
	{Category: CategoryMouse, Keys: "double click", Desc: "select word, choose row"},
	{Category: CategoryMouse, Keys: "triple click", Desc: "select line"},
	{Category: CategoryMouse, Keys: "drag", Desc: "select and copy"},
	{Category: CategoryMouse, Keys: "wheel", Desc: "scroll chat, sidebar, lists"},
	{Category: CategoryMouse, Keys: "click star", Desc: "pin or unpin the model"},
	{Category: CategoryMouse, Keys: "click ctx chip", Desc: "open the context overlay (compact mode)"},
	{Category: CategoryMouse, Keys: "click model / thinking", Desc: "switch model / reasoning effort"},
	{Category: CategoryMouse, Keys: "click header", Desc: "fold sidebar section"},
	{Category: CategoryMouse, Keys: "click skill", Desc: "open the skill"},
	{Category: CategoryMouse, Keys: "click CONTEXT", Desc: "open the context overlay"},
	{Category: CategoryMouse, Keys: "click card", Desc: "expand tool card"},

	{Category: CategorySession, Keys: dialog.KeyEnter, Desc: "send"},
	{Category: CategorySession, Keys: "esc", Desc: "cancel the agent"},
	{Category: CategorySession, Keys: "ctrl+c", Desc: "clear the editor"},
	{Category: CategorySession, Keys: "ctrl+d", Desc: "quit (empty editor)"},
	{Category: CategorySession, Keys: "ctrl+z", Desc: "suspend (legacy terminal; undo in kitty)"},
	{
		Category: CategorySession, Keys: "ctrl+shift+s",
		Desc: "focus the sidebar (arrows, j/k, pgup/pgdn, home/end scroll it; esc leaves)",
	},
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

// Documented reports whether the table has a line for the overlay key name.
func Documented(name keys.Name) bool {
	for _, b := range Bindings {
		if b.Name == name {
			return true
		}
	}

	return false
}
