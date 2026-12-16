// The commands overlay of ctrl+p: every overlay and silent action as one list, fuzzily filtered, each with its key.

package frontend

import (
	"cmp"
	"slices"
	"strings"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/keybinds"
	"github.com/8-six/pig-crush/frontend/modelpicker"
)

// palettePick is the kind of the chooser that lists the commands, opened by ctrl+p.
const palettePick = "commands"

// paletteCommand is one line of the commands overlay. A command with a Send is a slash command for PiG, which runs only
// while the editor takes input; any other command is carried out by the frontend, which looks it up by ID.
type paletteCommand struct {
	ID, Title string
	Bind      string // the keybinds.Bindings ID whose keys the row shows
	Send      string
}

// IDs of the commands the frontend carries out itself.
const (
	paletteModel         = "model"
	paletteThinking      = "thinking"
	paletteNextModel     = "next-model"
	palettePreviousModel = "previous-model"
	paletteContext       = "context"
	palettePruning       = "pruning"
	paletteQuota         = "quota"
	paletteCheckpoints   = "checkpoints"
	paletteAgents        = "agents"
	palettePruned        = "pruned"
	paletteTodo          = "todos"
	paletteSessions      = "sessions"
	paletteSettings      = "settings"
	paletteKeybinds      = "keybinds"
)

// paletteList is the commands overlay, in the order it shows them.
func paletteList() []paletteCommand {
	return []paletteCommand{
		{ID: paletteModel, Title: "Switch Model", Bind: keybinds.BindModel},
		{ID: paletteThinking, Title: "Reasoning Effort"},
		{ID: paletteNextModel, Title: "Next Model"},
		{ID: palettePreviousModel, Title: "Previous Model"},
		{ID: paletteContext, Title: "Context", Bind: keybinds.BindContext},
		{ID: palettePruning, Title: "Pruning"},
		{ID: "prune-now", Title: "Prune Now", Send: "/prune now"},
		{ID: "prune-on", Title: "Prune On", Send: "/prune on"},
		{ID: "prune-off", Title: "Prune Off", Send: "/prune off"},
		{ID: palettePruned, Title: "Pruned Results", Bind: keybinds.BindPruned},
		{ID: paletteQuota, Title: "Quota", Bind: keybinds.BindQuota},
		{ID: paletteCheckpoints, Title: "Checkpoints", Bind: keybinds.BindCheckpoints},
		{ID: paletteAgents, Title: "Agents", Bind: keybinds.BindAgents},
		{ID: "switch-mode", Title: "Switch Mode", Send: "/agent"},
		{ID: "undo", Title: "Undo", Send: "/undo"},
		{ID: "redo", Title: "Redo", Send: "/redo"},
		{ID: paletteSessions, Title: "Sessions", Bind: keybinds.BindSessions},
		{ID: paletteSettings, Title: "Settings", Bind: keybinds.BindSettings},
		{ID: paletteKeybinds, Title: "Keybinds", Bind: keybinds.BindKeybinds},
		{ID: paletteTodo, Title: "To-Do List", Bind: keybinds.BindTodo},
		{ID: "tools", Title: "Tools", Send: "/tools"},
		{ID: "cost", Title: "Cost", Send: "/cost"},
		{ID: "prompts", Title: "System Prompt", Send: "/prompts"},
	}
}

// available reports whether the slash command c sends is registered, or c sends none.
func (c paletteCommand) available(registered []string) bool {
	if c.Send == "" || registered == nil {
		return true
	}

	name, _, _ := strings.Cut(strings.TrimPrefix(c.Send, "/"), " ")

	return slices.Contains(registered, name)
}

// paletteFind is the command with the id.
func paletteFind(id string) (paletteCommand, bool) {
	for _, c := range paletteList() {
		if c.ID == id {
			return c, true
		}
	}

	return paletteCommand{}, false
}

// paletteEntries are the commands whose title fuzzily matches query (see [dialog.Fuzzy]), best first, as chooser rows
// showing their keys; with no query they keep the order of [paletteList]. registered are the slash commands extensions
// registered: a command whose Send names another is left out, as its extension is not installed. A nil registered list
// is unknown and leaves every command in.
func paletteEntries(query string, registered []string) []modelpicker.Entry {
	type scored struct {
		entry modelpicker.Entry
		score int
	}

	list := paletteList()
	found := make([]scored, 0, len(list))

	for _, c := range list {
		if !c.available(registered) {
			continue
		}

		if score, _, ok := dialog.Fuzzy(c.Title, query); ok {
			entry := modelpicker.Entry{Value: c.ID, Title: c.Title, Detail: keybinds.KeysOf(c.Bind)}
			found = append(found, scored{entry, score})
		}
	}

	slices.SortStableFunc(found, func(a, b scored) int { return cmp.Compare(b.score, a.score) })

	entries := make([]modelpicker.Entry, len(found))
	for i, f := range found {
		entries[i] = f.entry
	}

	return entries
}
