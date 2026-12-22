package frontend

import (
	"cmp"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/editor"
	"github.com/8-six/truffle/frontend/sessions"
)

const (
	sessionsID        = "truffle/sessions"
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
			title: row.Title, age: sessions.Age(s.sessions.now, row.Modified), id: row.ID, current: row.Current,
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
			Title: deleteTitle, Text: "Delete " + strconv.Quote(c.title) + "? This cannot be undone.",
			Hints: []dialog.Hint{{Key: "y", Desc: "delete"}, {Key: "n", Desc: keyCancel}},
		}, s.dialogArea())
	}

	entries := s.sessionEntries()
	rows := make([]dialog.Row, len(entries))

	for i, e := range entries {
		rows[i] = dialog.Row{Title: e.title, Info: e.age, Current: e.current, Match: e.match}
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
