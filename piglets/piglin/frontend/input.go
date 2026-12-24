package frontend

import (
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/chat"
	"github.com/8-six/piglin/frontend/editor"
	"github.com/8-six/piglin/frontend/keybinds"
	"github.com/8-six/piglin/frontend/keys"
	"github.com/8-six/piglin/frontend/modelpicker"
)

// nextModeCommand is pig-durable's command that, without a mode name, switches to the next primary mode.
const nextModeCommand = "/agent mode"

// backgroundCommand is pig-durable's command that moves the subagents the main session waits on to the background.
const backgroundCommand = "/agent bg"

// HandleInput takes mouse, scroll keys and card focus. Other keys stay with PiG.
//
//nolint:cyclop // one branch per layer that may take a key, the topmost first
func (s *session) HandleInput(input string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.noteKeyboard(input)

	if s.backgroundReply(input) {
		return false
	}

	if !keys.IsTerminalReply(input) && !s.starting() {
		s.chat.FinishStartup()
	}

	if key, isKey := keys.Parse(input); isKey && !key.Release {
		s.readToasts()
	}

	if events, ok := mouseParse(input); ok {
		s.handleMouse(events)

		return true
	}

	if taken, open := s.openDialogInput(input); open {
		return taken
	}

	if s.workKey(input) || s.focusedCardKey(input) {
		return true
	}

	if s.shortcut(input) {
		return true
	}

	if key, _ := keys.Parse(input); key.Name != keys.Escape { // esc types nothing
		s.typedAt = time.Now()
	}

	ed, hasEditor := editorNode(s.dock)

	if hasEditor && s.editorKey(input, ed) {
		return true
	}

	s.sel = composerSel{}

	return s.editOrScroll(input)
}

// starting reports whether PiG still starts. A key pressed then must not end the startup, or its later lines show.
func (s *session) starting() bool {
	ed, ok := editorNode(s.dock)

	return ok && !ed.Sendable
}

// openDialogInput gives a key to what is open over the chat; open is false when nothing is. An extension's overlay gets
// its keys from PiG.
func (s *session) openDialogInput(input string) (taken, open bool) {
	if s.overlayOpen() {
		return s.overlayInput(input), true
	}

	if _, ok := s.dockedOverlay(); ok {
		return s.dockKey(input), true
	}

	if _, _, ok := s.pickerNode(); ok {
		return s.dialogInput(input), true
	}

	return false, s.capturingOverlay()
}

// dialogInput handles a key for the open selector or settings.
func (s *session) dialogInput(input string) bool {
	taken := s.closesSettings(input) || s.pickerInput(input)
	if taken {
		_ = s.paint() // a failed repaint is retried by the next one
	}

	return taken
}

// editorKey takes the keys of the editor that do more here than in PiG.
func (s *session) editorKey(input string, ed fe.Editor) bool {
	return s.quitKey(input, ed) || s.ownCommandKey(input, ed) || s.composerKey(input, ed)
}

// Escape then ctrl+u on a legacy terminal, which PiG reads as alt+ctrl+u.
const legacyEscapeCtrlU = "\x1b\x15"

// noteUndo records what an undo left once a frame shows it.
func (s *session) noteUndo() {
	if !s.redo.pending {
		return
	}

	if ed, ok := editorNode(s.dock); ok && ed.Text != s.redo.before {
		s.redo.after, s.redo.pending, s.redo.ready = ed.Text, false, true
	}
}

// escapeCtrlU carries out Escape then ctrl+u when a legacy terminal sends both keys in one sequence.
func (s *session) escapeCtrlU(input string, ed fe.Editor) bool {
	if input != legacyEscapeCtrlU {
		return false
	}

	base, field := s.composerField(ed)
	field.Press(keys.Key{Name: keys.Text, Text: "u", Ctrl: true})
	s.applyField(base, field)

	return true
}

// editOrScroll: ctrl+home and ctrl+end scroll while the editor is empty.
func (s *session) editOrScroll(input string) bool {
	ed, hasEditor := editorNode(s.dock)

	if hasEditor && s.escapeCtrlU(input, ed) {
		return true
	}

	if key, ok := chat.DecodeKey(input); ok && (key == chat.KeyTop || key == chat.KeyBottom) &&
		(!hasEditor || ed.Text == "") {
		s.chat.Press(key)
		_ = s.paint() // a failed repaint is retried by the next one

		return true
	}

	if hasEditor && s.editAction(input, ed) {
		return true
	}

	if !s.chat.HandleKey(input) {
		return false
	}

	_ = s.paint() // a failed repaint is retried by the next one

	return true
}

// focusedCardKey expands the clicked card on space.
func (s *session) focusedCardKey(input string) bool {
	if s.spaceExpands(input) {
		s.chat.Toggle(s.mouse.focusedCard)
		_ = s.paint() // a failed repaint is retried by the next one

		return true
	}

	if input != " " {
		s.mouse.focusedCard = ""
	}

	return false
}

// shortcut handles the frontend's global keys.
func (s *session) shortcut(input string) bool {
	ed, hasEditor := editorNode(s.dock)

	empty := hasEditor && ed.Text == "" && time.Since(s.typedAt) > typedWindow

	if s.openByKey(input) {
		_ = s.paint() // a failed repaint is retried by the next one

		return true
	}

	if keybinds.CyclesMode(input) && s.live.state.Agents != nil {
		s.sendCommand(nextModeCommand)

		return true
	}

	if keybinds.Backgrounds(input) && s.live.state.Agents.Foreground() {
		s.sendCommand(backgroundCommand)

		return true
	}

	if keybinds.OpensCommands(input) {
		s.openCommands()

		return true
	}

	if keybinds.Opens(input, empty) {
		s.openKeybinds()

		return true
	}

	if !hasEditor || !editor.IsNewline(input) {
		return false
	}

	s.env.Edit(editor.NewlineEdit(ed.Text, ed.Cursor))
	s.sel = composerSel{}

	return true
}

// openByKey opens the overlay whose own key input is, and reports whether there was one.
func (s *session) openByKey(input string) bool {
	switch {
	case keybinds.OpensContext(input):
		s.openContext()
	case keybinds.OpensQuota(input):
		s.openQuota()
	case keybinds.OpensAgents(input):
		s.openAgents()
	case keybinds.OpensPruned(input):
		s.openPruned()
	case keybinds.OpensTodo(input):
		s.openTodos()
	case keybinds.OpensSessions(input):
		s.openSessions()
	case keybinds.OpensModel(input):
		s.openChooser(modelpicker.PickModel)
	case keybinds.OpensSettings(input):
		s.openSettings()
	default:
		return false
	}

	return true
}
