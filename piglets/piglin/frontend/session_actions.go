package frontend

import (
	"strconv"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/editor"
	"github.com/8-six/piglin/frontend/keybinds"
	"github.com/8-six/piglin/frontend/keys"
)

// sessionsInput handles a key while the session list is open and reports whether it took it.
func (s *session) sessionsInput(input string) bool {
	if keybinds.OpensSessions(input) {
		s.closeViewerAndOverlay()
		_ = s.paint() // a failed repaint is retried by the next one

		return true
	}

	key, ok := keys.Parse(input)
	if !ok {
		return false
	}

	if key.Release {
		return true
	}

	entries := s.sessionEntries()
	if s.sessionModalKey(key) || s.sessionActionKey(key, entries) {
		s.mouse.clearSelection()
		_ = s.paint() // a failed repaint is retried by the next one

		return true
	}

	switch cmd := dialog.Bind(key); cmd { //nolint:exhaustive // the other commands are filter text or nothing
	case dialog.CmdClose:
		hidden := s.hidesReport(s.reportOverlay)
		s.closeViewer()
		s.mouse.clearSelection()
		_ = s.paint() // a failed repaint is retried by the next one

		return !hidden
	case dialog.CmdSelect:
		s.applySessionPick(entries)
	case dialog.CmdUp, dialog.CmdDown, dialog.CmdPageUp, dialog.CmdPageDown, dialog.CmdTop, dialog.CmdBottom:
		s.sessionsMove(cmd, len(entries))
	default:
		before := s.sessions.filter.String()
		if !s.sessionsFilter(key) {
			return false
		}

		if s.sessions.filter.String() != before {
			s.sessions.selected = 0
		}
	}

	s.mouse.clearSelection()
	_ = s.paint() // a failed repaint is retried by the next one

	return true
}

// sessionModalKey routes a key to the open rename input or delete confirmation and reports whether one was open.
func (s *session) sessionModalKey(key keys.Key) bool {
	switch {
	case s.sessions.rename != nil:
		s.sessionRenameKey(key)

		return true
	case s.sessions.confirm != nil:
		s.sessionDeleteKey(key)

		return true
	default:
		return false
	}
}

// sessionActionKey clears the filter for esc, or runs ctrl+r rename or ctrl+d delete on the highlighted session row. It
// reports whether key was one of them.
func (s *session) sessionActionKey(key keys.Key, entries []sessionEntry) bool {
	if s.clearsSessions(key) {
		return true
	}

	if key.Name == keys.Tab {
		s.turnSessions()

		return true
	}

	at := min(s.sessions.selected, len(entries)-1)
	if !key.Char("r") && !key.Char("d") || at < 0 {
		return false
	}

	switch {
	case entries[at].newSession: // the row has nothing to rename or delete
		return true
	case key.Char("r"):
		field := editor.NewField(entries[at].title)
		field.Anchor = 0 // typing replaces the name
		s.sessions.rename = &sessionRename{id: entries[at].id, field: field}

		return true
	default:
		if entries[at].current {
			s.showLevelToast("Cannot delete the current session", fe.ToastError)

			return true
		}

		s.sessions.confirm = &sessionConfirm{id: entries[at].id, title: entries[at].title}

		return true
	}
}

// sessionRenameKey edits the open rename input: enter submits it, esc returns to the list.
func (s *session) sessionRenameKey(key keys.Key) {
	r := s.sessions.rename
	if r == nil {
		return
	}

	switch {
	case key.Name == keys.Escape:
		s.sessions.rename = nil
	case key.Name == keys.Enter:
		s.submitSessionRename()
	case key.Char("c") && r.field.HasSelection():
		s.copySelection(r.field)
	case key.Char("x") && r.field.HasSelection():
		s.copySelection(r.field)
		r.field.DeleteSelection()
	default:
		r.field.Press(key)
	}
}

// sessionDeleteKey handles the open delete confirmation: enter presses the focused button, y deletes, esc returns to
// the list.
func (s *session) sessionDeleteKey(key keys.Key) {
	c := s.sessions.confirm
	if c == nil {
		return
	}

	switch {
	case switchesButton(key):
		c.yes = !c.yes
	case key.Name == keys.Escape, key.Plain() && key.Text == "n", key.Name == keys.Enter && !c.yes:
		s.sessions.confirm = nil
	case key.Name == keys.Enter, key.Plain() && key.Text == "y":
		s.sessions.confirm = nil
		s.closeViewerAndOverlay()
		s.mouse.clearSelection()
		s.sendCommand("/sessions delete " + c.id)
	default:
	}
}

// submitSessionRename closes the list and renames the picked session when the name is not empty.
func (s *session) submitSessionRename() {
	r := s.sessions.rename
	if r == nil {
		return
	}

	name := strings.TrimSpace(r.field.String())
	if name == "" {
		return
	}

	s.sessions.rename = nil
	s.closeViewerAndOverlay()
	s.mouse.clearSelection()
	s.sendCommand("/sessions rename " + r.id + " " + name)
}

// sessionsFilter edits the filter field with a key and reports whether the field took it.
func (s *session) sessionsFilter(key keys.Key) bool {
	return s.sessions.filter.Press(key)
}

// clearsSessions empties the filter for an esc and reports whether it had text.
func (s *session) clearsSessions(key keys.Key) bool {
	if dialog.Bind(key) != dialog.CmdClose || s.sessions.filter.String() == "" {
		return false
	}

	s.sessions.filter, s.sessions.selected = editor.NewField(""), 0

	return true
}

// sessionsMove moves the highlight over total entries.
func (s *session) sessionsMove(cmd dialog.Command, total int) {
	if at := dialog.Step(total, s.sessions.selected, cmd); at >= 0 {
		s.sessions.selected = at
	}
}

// applySessionPick closes the list and carries out the picked row: a new session, or a switch by the session's id.
func (s *session) applySessionPick(entries []sessionEntry) {
	at := min(s.sessions.selected, len(entries)-1)
	if at < 0 {
		return
	}

	pick := entries[at]

	s.closeViewerAndOverlay()
	s.mouse.clearSelection()

	if pick.newSession {
		s.sendCommand("/new")

		return
	}

	if pick.id == "" {
		return
	}

	s.sendCommand("/sessions switch " + pick.id)
}

// sessionsClick picks the clicked row.
func (s *session) sessionsClick(at mousePoint) bool {
	index, err := strconv.Atoi(s.hotName(at, kindRow))
	if err != nil {
		return false
	}

	entries := s.sessionEntries()
	if index < 0 || index >= len(entries) {
		return false
	}

	s.sessions.selected = index
	s.applySessionPick(entries)

	return true
}
