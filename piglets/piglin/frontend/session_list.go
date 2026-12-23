package frontend

import (
	"cmp"
	"slices"
	"strconv"
	"time"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/editor"
	"github.com/8-six/piglin/frontend/sessions"
	"github.com/8-six/piglin/frontend/style"
)

const (
	sessionsID        = "piglin/sessions"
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

	scope     string         // the view shown
	all       []sessions.Row // every folder's sessions, as last read
	allReader sessions.Reader
	loading   bool // a goroutine reads them, and has allReader

	rename  *sessionRename  // open rename input, nil while the list itself shows
	confirm *sessionConfirm // open delete confirmation, nil while the list itself shows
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
	info       string
	id         string
	current    bool
	newSession bool
	match      []int
}

// openSessions shows the workspace's session list, read from the session files on every open.
func (s *session) openSessions() {
	s.resetSessions()
	s.showSessions(scopeFolder)

	s.viewer = viewerSessions
	s.clearHover()
	s.mouse.clearSelection()
}

// sessionEntries are New session and the matching sessions.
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
			title: row.Title, info: s.sessionInfo(row), id: row.ID, current: row.Current,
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
			Hints: []dialog.Hint{{Key: "y", Desc: "delete"}, {Key: "n/esc", Desc: keyCancel}},
		}, s.dialogArea())
	}

	entries := s.sessionEntries()
	rows := make([]dialog.Row, len(entries))

	for i, e := range entries {
		rows[i] = dialog.Row{Title: e.title, Info: e.info, Current: e.current, Match: e.match}
	}

	f := s.sessions.filter
	hints := []dialog.Hint{
		dialog.HintChoose,
		{Key: keyEnter, Desc: "select"},
		{Key: "ctrl+r", Desc: "rename"},
		{Key: "ctrl+d", Desc: "delete"},
		dialog.HintTabs,
		dialog.HintClose,
	}

	status := ""
	if s.sessions.loading && s.sessions.scope == scopeAll {
		status = "Reading every folder's sessions" + style.Ellipsis
	}

	return s.modal.Choose(s.palette, sessionsID, dialog.Choice{
		Title: sessionsTitle, Views: []string{scopeFolder, scopeAll}, View: s.sessions.scope, Status: status,
		Rows: rows, Selected: min(s.sessions.selected, len(rows)-1),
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
