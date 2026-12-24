package frontend

import (
	"slices"
	"testing"
)

func TestSessionsInput_RenameDeleteAndSwitch(t *testing.T) {
	for _, tt := range []struct {
		inputs []string
		want   string
	}{
		{[]string{"\x1b[B", "\x12", "a", "b", "\r"}, "/sessions rename 1 ab"},
		{[]string{"\x1b[B", "\x1b[B", "\x04", "y"}, "/sessions delete 2"},
		{[]string{"\x1b[B", "\x1b[B", "\r"}, "/sessions switch 2"},
		{[]string{"\r"}, "/new"},
	} {
		s, h := testSession(t)
		withEditor(s, "")
		twoSessions(s)
		s.sessions.selected = 0

		for _, input := range tt.inputs {
			if !s.sessionsInput(input) {
				t.Errorf("%q was not taken", input)
			}
		}

		if !slices.Equal(h.sent, []string{tt.want}) || s.viewerOpen() {
			t.Errorf("%q sent %q", tt.inputs, h.sent)
		}
	}
}

func TestSessionsInput_KeepsTheCurrentSession(t *testing.T) {
	s, h := testSession(t)
	twoSessions(s)
	s.sessions.selected = 1

	s.sessionsInput("\x04")

	if s.sessions.confirm != nil || lastToast(s).text == "" || len(h.sent) != 0 {
		t.Error("the current session can be deleted")
	}

	if !s.sessionsInput("\x1b") || s.viewerOpen() || s.sessionsClick(mousePoint{}) {
		t.Error("esc did not close")
	}
}

func TestSessionsInput_LettersFilterOnEveryRow(t *testing.T) {
	s, _ := testSession(t)
	twoSessions(s)
	s.sessions.selected = 1
	s.sessionsInput("r")
	s.sessionsInput("d")

	if s.sessions.rename != nil || s.sessions.confirm != nil || s.sessions.filter.String() != "rd" {
		t.Errorf("filter = %q", s.sessions.filter.String())
	}
}

func TestSessionsInput_RenameStartsFromTheName(t *testing.T) {
	s, _ := testSession(t)
	twoSessions(s)
	s.sessions.selected = 1
	s.sessionsInput("\x12")

	if r := s.sessions.rename; r == nil || r.field.String() != s.sessionEntries()[1].title || !r.field.HasSelection() {
		t.Errorf("rename = %+v", r)
	}
}

func TestSessionsInput_EscClearsTheFilterFirst(t *testing.T) {
	s, _ := testSession(t)
	twoSessions(s)
	s.sessionsInput("r")

	if !s.sessionsInput("\x1b") || s.sessions.filter.String() != "" || s.viewer != viewerSessions {
		t.Errorf("filter = %q, viewer = %v", s.sessions.filter.String(), s.viewer)
	}
}
