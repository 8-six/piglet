package frontend

import (
	"testing"

	"github.com/8-six/truffle/frontend/sessions"
)

func twoSessions(s *session) {
	s.openSessions()
	s.sessions.rows = []sessions.Row{{ID: "1", Title: "one", Current: true}, {ID: "2", Title: "two"}}
}

func TestSessionEntries_NewFirstThenFiltered(t *testing.T) {
	s, _ := testSession(t)
	twoSessions(s)

	if got := s.sessionEntries(); len(got) != 3 || !got[0].newSession || !got[1].current {
		t.Fatalf("entries = %+v", got)
	}

	s.sessions.filter.Text = []rune("two")

	if got := s.sessionEntries(); len(got) != 1 || got[0].id != "2" {
		t.Errorf("filtered = %+v", got)
	}
}

func TestSessionListBlock_ShowsTheOpenDialog(t *testing.T) {
	s, _ := testSession(t)
	twoSessions(s)

	scroll := sessionListScroll{s}
	scroll.Scroll(2)
	scroll.Scroll(-1)
	scroll.Page(1)
	scroll.Page(-1)
	scroll.Bottom()
	scroll.Top()

	list := s.sessionListBlock()
	s.sessions.rename = &sessionRename{id: "1"}
	rename := s.sessionListBlock()
	s.sessions.rename, s.sessions.confirm = nil, &sessionConfirm{id: "1", title: "one"}

	if len(list.Lines) == 0 || len(rename.Lines) == 0 || len(s.sessionListBlock().Lines) == 0 || s.sessions.selected != 0 {
		t.Errorf("selected = %d", s.sessions.selected)
	}
}
