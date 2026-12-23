package keybinds

import (
	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/editor"
	"github.com/8-six/piglin/frontend/keys"
	"github.com/8-six/piglin/frontend/style"
)

// Binding is one line of the keybinds overlay: what is pressed and what it does.
type Binding struct {
	Category string
	Keys     string
	Desc     string
	ID       string
	Name     keys.Name     // the overlay key this line documents, zero for none
	Action   editor.Action // the editing action this line documents, zero for none
	Kitty    bool          // the keys arrive only with the kitty keyboard protocol
	Slash    string        // the command that does the same without it, "" for none
	Legacy   bool          // the keys do this only without the protocol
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
	{
		Category: CategoryOverlays, Keys: "ctrl+,", Desc: "settings", ID: BindSettings,
		Kitty: true, Slash: "/settings",
	},
	{Category: CategoryOverlays, Keys: "shift+tab or alt+a", Desc: "next agent mode"},
	{Category: CategoryOverlays, Keys: "ctrl+b", Desc: "send the running subagent to the background"},
	{
		Category: CategoryOverlays, Keys: "ctrl+shift+j", Desc: "sessions", ID: BindSessions,
		Kitty: true, Slash: "/sessions",
	},
	{
		Category: CategoryOverlays, Keys: "ctrl+shift+c", Desc: "context", ID: BindContext,
		Kitty: true, Slash: "/context",
	},
	{
		Category: CategoryOverlays, Keys: "ctrl+shift+u", Desc: "quota", ID: BindQuota,
		Kitty: true, Slash: "/quota",
	},
	{
		Category: CategoryOverlays, Keys: "ctrl+shift+a", Desc: "agents", ID: BindAgents,
		Kitty: true, Slash: "/agent",
	},
	{
		Category: CategoryOverlays, Keys: "ctrl+shift+r", Desc: "pruned results", ID: BindPruned,
		Kitty: true, Slash: "/prune results",
	},
	{
		Category: CategoryOverlays, Keys: "ctrl+shift+t", Desc: "to-dos", ID: BindTodo,
		Kitty: true, Slash: "/todo",
	},
	{
		Category: CategoryOverlays, Keys: "ctrl+shift+b", Desc: "send the bash command to the background",
		Kitty: true, Slash: "/bg",
	},
	{Category: CategoryOverlays, Keys: "alt+w", Desc: "subagents, jobs and to-dos"},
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
		Desc: "undo", Action: editor.Undo, Kitty: true,
	},
	{Category: CategoryEditing, Keys: "ctrl+shift+z", Desc: "redo", Action: editor.Redo, Kitty: true},
	{Category: CategoryEditing, Keys: "ctrl+g", Desc: "open the text in $EDITOR"},
	{Category: CategoryEditing, Keys: "alt+" + style.ArrowUp, Desc: "take back the queued messages"},

	{Category: CategoryChat, Keys: dialog.KeyPages, Desc: "scroll the chat"},
	{Category: CategoryChat, Keys: "ctrl+home/end", Desc: "chat top / bottom (empty composer)"},
	{Category: CategoryChat, Keys: "ctrl+o", Desc: "expand or collapse every card"},
	{Category: CategoryChat, Keys: "ctrl+t", Desc: "show or hide the thinking"},

	{Category: CategoryDialogs, Keys: style.ArrowUp + "/" + style.ArrowDown, Desc: "move in lists", Name: keys.Up},
	{Category: CategoryDialogs, Keys: dialog.KeyPages, Desc: "page lists and viewers", Name: keys.PageUp},
	{Category: CategoryDialogs, Keys: "home/end", Desc: "first / last row", Name: keys.Home},
	{Category: CategoryDialogs, Keys: style.ArrowLeft + "/" + style.Arrow, Desc: "change value", Name: keys.Left},
	{Category: CategoryDialogs, Keys: "tab / shift+tab", Desc: "next / previous tab"},
	{Category: CategoryDialogs, Keys: "space", Desc: "toggle a boolean setting"},
	{Category: CategoryDialogs, Keys: "enter", Desc: "edit a setting"},
	{Category: CategoryDialogs, Keys: "ctrl+r", Desc: "reset a setting, rename a session"},
	{Category: CategoryDialogs, Keys: "ctrl+d", Desc: "delete a session"},
	{Category: CategoryDialogs, Keys: "j/k", Desc: "move, where there is no filter"},
	{Category: CategoryDialogs, Keys: "m", Desc: "switch mode (Agents)"},
	{Category: CategoryDialogs, Keys: "x", Desc: "stop the subagent or job (alt+w)"},
	{Category: CategoryDialogs, Keys: "p or alt+p", Desc: "pin the model (alt+p while filtering)"},
	{
		Category: CategoryDialogs, Keys: style.ArrowLeft + "/" + style.Arrow,
		Desc: "close / open a provider's models, while there is no filter",
	},
	{Category: CategoryDialogs, Keys: "ctrl+n", Desc: "connect or disconnect a provider (models)"},
	{Category: CategoryDialogs, Keys: "ctrl+o", Desc: "providers and routing of an OpenRouter model (models)"},
	{Category: CategoryDialogs, Keys: "type", Desc: "filter the list"},
	{Category: CategoryDialogs, Keys: dialog.KeyEnter, Desc: "select", Name: keys.Enter},
	{Category: CategoryDialogs, Keys: "esc or ctrl+c", Desc: "close; q too, where there is no filter", Name: keys.Escape},

	{Category: CategoryMouse, Keys: "click", Desc: "open, select, expand"},
	{Category: CategoryMouse, Keys: "double click", Desc: "select word, choose row"},
	{Category: CategoryMouse, Keys: "triple click", Desc: "select line"},
	{Category: CategoryMouse, Keys: "drag", Desc: "select and copy"},
	{Category: CategoryMouse, Keys: "wheel", Desc: "scroll chat, lists"},
	{Category: CategoryMouse, Keys: "click provider", Desc: "close or open its models"},
	{Category: CategoryMouse, Keys: "click star", Desc: "pin or unpin the model"},
	{Category: CategoryMouse, Keys: "click context", Desc: "open the context overlay"},
	{Category: CategoryMouse, Keys: "click model / thinking", Desc: "switch model / reasoning effort"},
	{Category: CategoryMouse, Keys: "click card", Desc: "expand tool card; space does it again"},

	{Category: CategorySession, Keys: dialog.KeyEnter, Desc: "send"},
	{Category: CategorySession, Keys: "esc", Desc: "cancel the agent"},
	{
		Category: CategorySession, Keys: "ctrl+c", Desc: "clear the editor, " + style.ArrowUp + " undoes that; twice, quit",
	},
	{Category: CategorySession, Keys: "ctrl+d", Desc: "quit (empty editor)"},
	{Category: CategorySession, Keys: "ctrl+z", Desc: "suspend", Legacy: true},
}

// Shown is the bindings that work on the terminal. Without the kitty keyboard protocol, a key that needs it gives way
// to its slash command.
//
//nolint:revive // the terminal has the protocol or not
func Shown(kitty bool) []Binding {
	shown := make([]Binding, 0, len(Bindings))

	for _, b := range Bindings {
		if b.Kitty && !kitty {
			b.Keys = b.Slash
		}

		if b.Keys != "" && (!b.Legacy || !kitty) {
			shown = append(shown, b)
		}
	}

	return shown
}

// KeysOf is the keys of the binding with the ID, or the command that stands for them, "" for none.
func KeysOf(id string, kitty bool) string {
	if id == "" {
		return "" // a command with no key must not borrow the first line that has no id
	}

	for _, b := range Shown(kitty) {
		if b.ID == id {
			return b.Keys
		}
	}

	return ""
}
