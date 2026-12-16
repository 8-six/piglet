package frontend

import (
	"fmt"
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/layout"
	"github.com/8-six/pig-crush/frontend/sidebar"
)

func sidebarFocusSession() *session {
	s := &session{columns: 140, rows: 40}
	s.live.state = sidebar.Live{UpdatedAt: 1, Skills: make([]sidebar.Skill, 30)}

	for i := range s.live.state.Skills {
		s.live.state.Skills[i] = sidebar.Skill{Name: fmt.Sprintf("skill-%02d", i)}
	}

	return s
}

func sidebarFocusRender(s *session) string {
	area := layout.Rect{X: 100, Y: 1, W: 39, H: 36}

	return ansi.Strip(strings.Join(s.sidebarRows(area, fe.Footer{}), "\n"))
}

func TestSidebarFocusTakesScrollKeys(t *testing.T) {
	s := sidebarFocusSession()

	if !strings.Contains(sidebarFocusRender(s), "skill-00") {
		t.Fatalf("initial sidebar lacks the first skill:\n%s", sidebarFocusRender(s))
	}

	if !s.HandleInput("\x1b[115;6u") || !s.sidebarFocused {
		t.Fatal("ctrl+shift+s did not focus the sidebar")
	}

	if !s.HandleInput("\x1b[F") || !s.sidebarFocused {
		t.Fatal("End was not taken by the focused sidebar")
	}

	if got := sidebarFocusRender(s); !strings.Contains(got, "skill-29") {
		t.Errorf("End did not scroll to the last skill:\n%s", got)
	}
}

func TestSidebarFocusLeavesOnEscapeAndPlainKey(t *testing.T) {
	s := sidebarFocusSession()

	if !s.HandleInput("\x1b[115;6u") || !s.sidebarFocused {
		t.Fatal("ctrl+shift+s did not focus the sidebar")
	}

	if !s.HandleInput("\x1b") || s.sidebarFocused {
		t.Error("esc did not leave sidebar focus")
	}

	if !s.HandleInput("\x1b[115;6u") || !s.sidebarFocused {
		t.Fatal("ctrl+shift+s did not focus the sidebar again")
	}

	if s.HandleInput("x") || s.sidebarFocused {
		t.Error("a plain key was taken or kept sidebar focus")
	}
}

func TestSidebarFocusIgnoresCompactLayout(t *testing.T) {
	s := &session{columns: 100, rows: 30}
	s.HandleInput("\x1b[115;6u")

	if s.sidebarFocused {
		t.Error("a compact screen with no sidebar entered focus")
	}
}
