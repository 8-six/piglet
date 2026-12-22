package frontend

import (
	"cmp"
	"slices"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/keybinds"
	"github.com/8-six/truffle/frontend/modelpicker"
)

// commandActions carries out the commands of the ctrl+p list that act in the frontend, by command ID.
func commandActions() map[string]func(*session) {
	return map[string]func(*session){
		paletteModel:         func(s *session) { s.openChooser(modelpicker.PickModel) },
		paletteThinking:      func(s *session) { s.openChooser(modelpicker.PickThinking) },
		paletteNextModel:     func(s *session) { s.stepModel(1) },
		palettePreviousModel: func(s *session) { s.stepModel(-1) },
		paletteContext:       (*session).openContext,
		palettePruning:       (*session).openPruning,
		paletteQuota:         (*session).openQuota,
		palettePruned:        (*session).openPruned,
		paletteTodo:          (*session).openTodo,
		paletteSessions:      (*session).openSessions,
		paletteAgents:        (*session).openAgents,
		paletteSettings:      (*session).openSettings,
		paletteKeybinds:      (*session).openKeybinds,
	}
}

// runCommand carries out the command with the id.
func (s *session) runCommand(id string) {
	if act, ok := commandActions()[id]; ok {
		act(s)

		return
	}

	if c, ok := paletteFind(id); ok && c.Send != "" {
		s.sendCommand(c.Send)
	}
}

// stepModel switches to the model step places after the current one.
func (s *session) stepModel(step int) {
	next, ok := s.chooseList().Neighbour(step)
	if !ok {
		s.showLevelToast("No other model to switch to", fe.ToastError)

		return
	}

	s.sendCommand(modelCommand + next.Value)
}

// sendCommand submits a slash command to PiG, or says why it cannot while PiG is not taking input.
func (s *session) sendCommand(text string) {
	if ed, ok := editorNode(s.dock); !ok || !ed.Sendable || s.env.Send == nil {
		s.showLevelToast("Cannot do that now: PiG is not taking input", fe.ToastError)

		return
	}

	s.env.Send(text)
}

// palettePick is the kind of the chooser that lists the commands, opened by ctrl+p.
const palettePick = "commands"

// paletteCommand is one line of the commands overlay.
type paletteCommand struct {
	ID, Title string
	Group     string // the section the row sits under while the filter is empty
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
	paletteAgents        = "agents"
	palettePruned        = "pruned"
	paletteTodo          = "todos"
	paletteSessions      = "sessions"
	paletteSettings      = "settings"
	paletteKeybinds      = "keybinds"
)

// The sections of the commands overlay, in the order they show.
const (
	groupModel    = "Model"
	groupContext  = "Context & pruning"
	groupAgents   = "Agents"
	groupSession  = "Session"
	groupSettings = "Settings"
)

// paletteList is the commands overlay, in the order it shows them; each section's rows sit together.
func paletteList() []paletteCommand {
	return []paletteCommand{
		{ID: paletteModel, Title: "Switch Model", Group: groupModel, Bind: keybinds.BindModel},
		{ID: paletteThinking, Title: "Reasoning Effort", Group: groupModel},
		{ID: paletteNextModel, Title: "Next Model", Group: groupModel},
		{ID: palettePreviousModel, Title: "Previous Model", Group: groupModel},
		{ID: paletteContext, Title: "Context", Group: groupContext, Bind: keybinds.BindContext},
		{ID: palettePruning, Title: "Pruning", Group: groupContext},
		{ID: "prune-now", Title: "Prune Now", Group: groupContext, Send: "/prune now"},
		{ID: "prune-on", Title: "Prune On", Group: groupContext, Send: "/prune on"},
		{ID: "prune-off", Title: "Prune Off", Group: groupContext, Send: "/prune off"},
		{ID: palettePruned, Title: "Pruned Results", Group: groupContext, Bind: keybinds.BindPruned},
		{ID: paletteAgents, Title: "Agents", Group: groupAgents, Bind: keybinds.BindAgents},
		{ID: "switch-mode", Title: "Switch Mode", Group: groupAgents, Send: "/agent"},
		{ID: paletteSessions, Title: "Sessions", Group: groupSession, Bind: keybinds.BindSessions},
		{ID: paletteTodo, Title: "To-Do List", Group: groupSession, Bind: keybinds.BindTodo},
		{ID: "cost", Title: "Cost", Group: groupSession, Send: "/cost"},
		{ID: paletteQuota, Title: "Quota", Group: groupSession, Bind: keybinds.BindQuota},
		{ID: "tools", Title: "Tools", Group: groupSession, Send: "/tools"},
		{ID: "prompts", Title: "System Prompt", Group: groupSession, Send: "/prompts"},
		{ID: paletteSettings, Title: "Settings", Group: groupSettings, Bind: keybinds.BindSettings},
		{ID: paletteKeybinds, Title: "Keybinds", Group: groupSettings, Bind: keybinds.BindKeybinds},
	}
}

// detail is what the row shows on the right: the keys of its binding, or else the slash command it sends, so every
// row says how to reach it without the overlay.
func (c paletteCommand) detail() string {
	if bound := keybinds.KeysOf(c.Bind); bound != "" {
		return bound
	}

	return c.Send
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
// showing their keys; with no query they keep the order of [paletteList].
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
			entry := modelpicker.Entry{Value: c.ID, Title: c.Title, Detail: c.detail(), Info: c.Group}
			found = append(found, scored{entry, score})
		}
	}

	slices.SortStableFunc(found, func(a, b scored) int { return cmp.Compare(b.score, a.score) })

	entries := make([]modelpicker.Entry, len(found))
	for i, f := range found {
		entries[i] = f.entry
	}

	if query != "" {
		return entries
	}

	return paletteSections(entries)
}

// paletteSections puts a section label before each run of commands of one group, as the model overlay does with
// providers; a filtered list is ranked by score, so it shows no sections.
func paletteSections(entries []modelpicker.Entry) []modelpicker.Entry {
	rows := make([]modelpicker.Entry, 0, len(entries)+len(entries)/2) // room for the labels
	group := ""

	for _, entry := range entries {
		if entry.Info != group {
			rows = append(rows, groupGap(rows)...)
			rows = append(rows, modelpicker.Entry{Title: entry.Info, Header: true})
			group = entry.Info
		}

		rows = append(rows, entry)
	}

	return rows
}

// openCommands opens the commands overlay.
func (s *session) openCommands() {
	s.openChooser(palettePick)
	_ = s.paint() // a failed repaint is retried by the next one
}
