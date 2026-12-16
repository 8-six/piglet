package frontend

import (
	"cmp"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/editor"
	"github.com/8-six/pig-crush/frontend/keybinds"
	"github.com/8-six/pig-crush/frontend/keys"
	"github.com/8-six/pig-crush/frontend/sessions"
	"github.com/8-six/pig-crush/frontend/style"
)

const (
	sessionsID        = "pig-crush/sessions"
	sessionsRenameID  = sessionsID + "/rename"
	sessionsConfirmID = sessionsID + "/delete"
	sessionsTitle     = "Sessions"
	newSessionTitle   = "New session"
	renameTitle       = "Rename session"
	deleteTitle       = "Delete session"
)

// sessionList is the own session list: the filter, the highlighted entry, the rows read from disk and their clock.
type sessionList struct {
	filter   editor.Field
	selected int
	rows     []sessions.Row
	now      time.Time
	reader   sessions.Reader
	rename   *sessionRename  // open rename input, nil while the list itself shows
	confirm  *sessionConfirm // open delete confirmation, nil while the list itself shows
}

// sessionRename is the open rename input: the session's id ("" for the current empty row) and the name typed so far.
type sessionRename struct {
	id    string
	field editor.Field
}

// sessionConfirm is the open delete confirmation: the session's id and the title it names in the dialog.
type sessionConfirm struct {
	id    string
	title string
}

// sessionEntry is one row of the session list: the New session action or a session from disk.
type sessionEntry struct {
	title      string
	age        string
	id         string
	current    bool
	newSession bool
	match      []int
}

// openSessions shows the workspace's session list, read from the session files on every open.
func (s *session) openSessions() {
	now := time.Now()
	foot := s.currentFooter()
	path := s.live.sessionFile
	dir := ""

	if path != "" {
		dir = filepath.Dir(path)
	}

	s.sessions.now = now
	s.sessions.filter = editor.NewField("")
	s.sessions.rows = s.sessions.reader.List(dir, path, foot.SessionName, now)
	s.sessions.selected = 0
	s.sessions.rename = nil
	s.sessions.confirm = nil

	for i, e := range s.sessionEntries() {
		if e.current {
			s.sessions.selected = i

			break
		}
	}

	s.viewer = viewerSessions
	s.clearHover()
	s.mouse.clearSelection()
}

// sessionEntries are the New session row and the sessions that fuzzily match the filter, best match first while
// filtering and newest first otherwise.
func (s *session) sessionEntries() []sessionEntry {
	query := s.sessions.filter.String()

	type scored struct {
		entry sessionEntry
		score int
	}

	entries := make([]scored, 0, len(s.sessions.rows)+1)

	add := func(e sessionEntry) {
		if e.current {
			e.title = style.StatusDot + " " + e.title
		}

		score, match, ok := dialog.Fuzzy(e.title, query)
		if !ok {
			return
		}

		e.match = match
		entries = append(entries, scored{entry: e, score: score})
	}

	add(sessionEntry{title: newSessionTitle, newSession: true})

	for _, row := range s.sessions.rows {
		add(sessionEntry{
			title: row.Title, age: sessions.Age(s.sessions.now, row.Modified),
			id: row.ID, current: row.Current,
		})
	}

	if query != "" {
		slices.SortStableFunc(entries, func(a, b scored) int { return cmp.Compare(b.score, a.score) })
	}

	out := make([]sessionEntry, len(entries))
	for i, e := range entries {
		out[i] = e.entry
	}

	return out
}

// sessionListBlock draws the open session list, or its rename input or delete confirmation while that is open.
func (s *session) sessionListBlock() dialog.Block {
	if r := s.sessions.rename; r != nil {
		return s.modal.Prompt(s.palette, sessionsRenameID, dialog.Prompt{
			Title: renameTitle,
			Input: dialog.Input{Text: r.field.String(), Cursor: r.field.Cursor, Anchor: r.field.Anchor},
			Hints: []dialog.Hint{{Key: keyEnter, Desc: "rename"}, {Key: keyEsc, Desc: keyCancel}},
		}, s.dialogArea())
	}

	if c := s.sessions.confirm; c != nil {
		return s.modal.Confirm(s.palette, sessionsConfirmID, dialog.Confirm{
			Title: deleteTitle,
			Text:  "Delete " + strconv.Quote(c.title) + "? This cannot be undone.",
			Hints: []dialog.Hint{{Key: "y", Desc: "delete"}, {Key: keyEsc, Desc: keyCancel}},
		}, s.dialogArea())
	}

	entries := s.sessionEntries()
	rows := make([]dialog.Row, len(entries))

	for i, e := range entries {
		rows[i] = dialog.Row{Title: e.title, Info: e.age, Match: e.match}
	}

	f := s.sessions.filter
	hints := []dialog.Hint{
		{Key: keyEnter, Desc: "choose"}, {Key: "r", Desc: "rename"}, {Key: "d", Desc: "delete"}, dialog.HintClose,
	}

	return s.modal.Choose(s.palette, sessionsID, dialog.Choice{
		Title: sessionsTitle, Rows: rows, Selected: min(s.sessions.selected, len(rows)-1),
		Filter: dialog.Input{Text: f.String(), Cursor: f.Cursor, Anchor: f.Anchor}, Hints: hints,
	}, s.dialogArea())
}

// sessionsViewer is the viewer registry entry of the session list.
func (s *session) sessionsViewer() viewer {
	return viewer{
		Keys: s.sessionsInput, Scroll: sessionListScroll{s}, Click: s.sessionsClick,
		Render: func() dialog.Block { return s.sessionListBlock() },
	}
}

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

	if s.sessionModalKey(key) {
		s.mouse.clearSelection()
		_ = s.paint() // a failed repaint is retried by the next one

		return true
	}

	entries := s.sessionEntries()
	if s.sessionActionKey(key, entries) {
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

// sessionActionKey runs r rename or d delete on the highlighted session row and reports whether key was one. Plain
// letters work while the filter is empty; alt+r and alt+d work while it has text, so both stay filter characters then.
func (s *session) sessionActionKey(key keys.Key, entries []sessionEntry) bool {
	at := min(s.sessions.selected, len(entries)-1)
	if at < 0 || key.Name != keys.Text || key.Ctrl || entries[at].newSession {
		return false
	}

	alt := key.Alt
	plain := key.Plain() && s.sessions.filter.String() == ""

	if !alt && !plain {
		return false
	}

	switch key.Text {
	case "r":
		s.sessions.rename = &sessionRename{id: entries[at].id, field: editor.NewField("")}

		return true
	case "d":
		if entries[at].current {
			s.showLevelToast("Cannot delete the current session", fe.ToastError)

			return true
		}

		s.sessions.confirm = &sessionConfirm{id: entries[at].id, title: entries[at].title}

		return true
	default:
		return false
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

// sessionDeleteKey handles the open delete confirmation: y deletes, esc returns to the list.
func (s *session) sessionDeleteKey(key keys.Key) {
	c := s.sessions.confirm
	if c == nil {
		return
	}

	if key.Name == keys.Escape {
		s.sessions.confirm = nil

		return
	}

	if key.Plain() && key.Text == "y" {
		s.sessions.confirm = nil
		s.closeViewerAndOverlay()
		s.mouse.clearSelection()
		s.sendCommand("/sessions delete " + c.id)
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

// sessionListScroll moves the list's highlight for the mouse wheel and a visual viewer's scrolling keys.
type sessionListScroll struct{ s *session }

// Scroll moves the highlight by delta rows.
func (r sessionListScroll) Scroll(delta int) {
	cmd := dialog.CmdDown
	if delta < 0 {
		cmd, delta = dialog.CmdUp, -delta
	}

	for range max(delta, 0) {
		r.s.sessionsMove(cmd, len(r.s.sessionEntries()))
	}
}

// Page moves the highlight by pages pages.
func (r sessionListScroll) Page(pages int) {
	cmd := dialog.CmdPageDown
	if pages < 0 {
		cmd, pages = dialog.CmdPageUp, -pages
	}

	for range max(pages, 0) {
		r.s.sessionsMove(cmd, len(r.s.sessionEntries()))
	}
}

// Top moves the highlight to the first row.
func (r sessionListScroll) Top() { r.s.sessionsMove(dialog.CmdTop, len(r.s.sessionEntries())) }

// Bottom moves the highlight to the last row.
func (r sessionListScroll) Bottom() { r.s.sessionsMove(dialog.CmdBottom, len(r.s.sessionEntries())) }
