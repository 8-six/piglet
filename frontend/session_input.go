package frontend

import (
	"time"

	"github.com/8-six/pig-crush/frontend/editor"
	"github.com/8-six/pig-crush/frontend/keybinds"
	"github.com/8-six/pig-crush/frontend/keys"
	"github.com/8-six/pig-crush/frontend/modelpicker"
)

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

	if s.sidebarKey(input) {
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
// overlay on "?" in an empty composer or ctrl+/, and a newline. It reports whether it took the key.
func (s *session) shortcut(input string) bool {
	ed, hasEditor := editorNode(s.dock)

	empty := hasEditor && ed.Text == "" && time.Since(s.typedAt) > typedWindow

	if s.openByKey(input) {
		_ = s.paint() // a failed repaint is retried by the next one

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
	case keybinds.OpensCheckpoints(input):
		s.openCheckpoints()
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
