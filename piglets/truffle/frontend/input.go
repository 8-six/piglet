package frontend

import (
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/truffle/frontend/chat"
	"github.com/8-six/truffle/frontend/editor"
	"github.com/8-six/truffle/frontend/keybinds"
	"github.com/8-six/truffle/frontend/keys"
	"github.com/8-six/truffle/frontend/modelpicker"
)

// nextModeCommand is pig-durable' command that, without a mode name, switches to the next primary mode.
const nextModeCommand = "/agent"

// backgroundCommand is pig-durable' command that moves the subagents the main session waits on to the background.
const backgroundCommand = "/agent-bg"

// HandleInput takes mouse reports, the chat's scroll keys and a space that expands the focused card; every other key
// stays with PiG's editor and selectors, which report the result in the next frame.
func (s *session) HandleInput(input string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !keys.IsTerminalReply(input) {
		s.chat.FinishStartup()
	}

	if events, ok := mouseParse(input); ok {
		s.handleMouse(events)

		return true
	}

	if s.overlayOpen() {
		return s.overlayInput(input)
	}

	if _, ok := s.dockedOverlay(); ok {
		return false
	}

	if _, _, open := s.pickerNode(); open {
		taken := s.pickerInput(input)
		if taken {
			_ = s.paint() // a failed repaint is retried by the next one
		}

		return taken
	}

	if s.workKey(input) {
		return true
	}

	if s.focusedCardKey(input) {
		return true
	}

	if s.shortcut(input) {
		return true
	}

	s.typedAt = time.Now()

	ed, hasEditor := editorNode(s.dock)

	if hasEditor && s.composerKey(input, ed) {
		return true
	}

	s.sel = composerSel{}

	return s.editOrScroll(input)
}

// legacyEscapeCtrlU is what a legacy terminal sends when Escape is pressed right before ctrl+u: ESC and the control
// byte 0x15 in one sequence, which PiG reads as alt+ctrl+u.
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

// editOrScroll gives a key to the frontend's editing keys, or to the chat's scroll keys: ctrl+home and ctrl+end scroll
// the chat while the editor is empty and move the cursor otherwise.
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

// focusedCardKey expands the clicked card on space and clears the card focus on any other key; it reports whether it
// took the key.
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

// shortcut carries out a key the frontend owns outside any overlay: the commands overlay on ctrl+p, the keybinds
// overlay on "?" in an empty composer or ctrl+/, the next agent mode on shift+tab, and a newline. It reports whether
// it took the key.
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
		s.openTodo()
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
