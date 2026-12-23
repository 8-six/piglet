package frontend

import (
	"path/filepath"
	"time"

	"github.com/8-six/piglin/extensions/pig-kit/rowtext"

	"github.com/8-six/piglin/frontend/editor"
	"github.com/8-six/piglin/frontend/sessions"
)

// The views of the session list.
const (
	scopeFolder = "This folder"
	scopeAll    = "All"
)

// openAllSessions shows the session list on every folder's sessions, as /resume does.
func (s *session) openAllSessions() {
	s.openSessions()
	s.showSessions(scopeAll)
}

// turnSessions shows the other view of the session list.
func (s *session) turnSessions() {
	if s.sessions.scope == scopeAll {
		s.showSessions(scopeFolder)
	} else {
		s.showSessions(scopeAll)
	}
}

// showSessions lists the sessions of scope and puts the highlight on the current one. The filter stays.
func (s *session) showSessions(scope string) {
	path, dir := s.live.sessionFile, ""
	if path != "" {
		dir = filepath.Dir(path)
	}

	l := &s.sessions
	l.scope, l.now, l.selected = scope, time.Now(), 0

	if scope == scopeAll {
		l.rows = l.all

		s.readAllSessions(dir, path)
	} else {
		l.rows = l.reader.List(dir, path, s.currentFooter().SessionName, l.now)
	}

	s.selectCurrentSession()
}

// readAllSessions reads every folder's sessions beside the input loop, as there may be thousands, then shows them.
func (s *session) readAllSessions(dir, path string) {
	l := &s.sessions
	if l.loading || dir == "" {
		return
	}

	l.loading = true

	go func() {
		rows := l.allReader.ListAll(dir, path) // only one read runs at a time

		s.mu.Lock()
		defer s.mu.Unlock()

		l.loading, l.all = false, rows

		if s.closed || s.viewer != viewerSessions || l.scope != scopeAll {
			return
		}

		picked := s.pickedSession()
		l.rows = rows

		s.selectCurrentSession()

		for i, e := range s.sessionEntries() {
			if picked != "" && e.id == picked {
				l.selected = i
			}
		}

		_ = s.paint() // a failed repaint is retried by the next one
	}()
}

// pickedSession is the id of the highlighted session, "" when none is.
func (s *session) pickedSession() string {
	entries := s.sessionEntries()
	if at := s.sessions.selected; at < len(entries) {
		return entries[at].id
	}

	return ""
}

// selectCurrentSession puts the highlight on the current session, when it is listed.
func (s *session) selectCurrentSession() {
	for i, e := range s.sessionEntries() {
		if e.current {
			s.sessions.selected = i

			return
		}
	}
}

// resetSessions closes the list's inputs and empties its filter.
func (s *session) resetSessions() {
	s.sessions.filter = editor.NewField("")
	s.sessions.rename = nil
	s.sessions.confirm = nil
}

// sessionInfo is a row's age, after its folder when the list has every folder's.
func (s *session) sessionInfo(row sessions.Row) string {
	age := rowtext.Age(s.sessions.now, row.Modified)
	if s.sessions.scope != scopeAll || row.Cwd == "" {
		return age
	}

	return filepath.Base(row.Cwd) + "  " + age
}
