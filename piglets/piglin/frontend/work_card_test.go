package frontend

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"
)

func TestWorkKey_TurnsPagesAndOpensDetails(t *testing.T) {
	s, _ := testSession(t)
	withWork(s)

	if s.workKey("\x1b[B") {
		t.Fatal("a closed card took a key")
	}

	for _, tt := range []struct{ input, want string }{
		{"\x1bw", "Subagents"},
		{"\r", "Subagent · explore"},
		{"\x1b", "Subagents"},
		{"\x1b[C", "Background jobs"},
		{"\x1b[B", "sleep 9"},
		{"\r", "Command"},
		{"\x1b", "Background jobs"},
		{"\x1b[C", "To-dos"},
		{"\x1b[D", "Background jobs"},
	} {
		if !s.workKey(tt.input) {
			t.Fatalf("%q was not taken", tt.input)
		}

		if got := ansi.Strip(strings.Join(s.workCard(s.foot, 80), "\n")); !strings.Contains(got, tt.want) {
			t.Errorf("after %q the card lacks %q:\n%s", tt.input, tt.want, got)
		}
	}

	if s.workKey("x") || s.workOpen {
		t.Error("typing did not close the card")
	}
}

func TestWorkClick_OpensAndClosesAPage(t *testing.T) {
	s, _ := testSession(t)
	withWork(s)

	s.workClick(workTarget)
	s.workClick(pageTodos)

	if !s.workOpen || s.page() != pageTodos || len(s.workHints()) != 2 {
		t.Errorf("page = %q, hints %+v", s.page(), s.workHints())
	}

	s.workClick(pageTodos)

	if s.workOpen {
		t.Error("a second click did not close")
	}

	s.foot, s.live.state.Agents, s.live.state.Tasks = fe.Footer{}, nil, nil

	if got := s.workCard(s.foot, 80); !strings.Contains(ansi.Strip(got[0]), "Nothing is running") || s.pageItems() != 0 {
		t.Errorf("empty = %q", got)
	}
}

func TestWorkKey_AnArrowNeverClosesAPage(t *testing.T) {
	s, _ := testSession(t)
	withWork(s)
	s.openPage(pageTodos)

	if !s.workKey("\x1b[B") || !s.workOpen {
		t.Error("↓ closed the to-dos")
	}

	_ = s.paint()

	if s.workKey("x") || strings.Contains(strings.Join(s.painted, ""), "To-dos") {
		t.Error("the closed page is still drawn")
	}
}

func TestOpenTodos_WithoutAListSaysSo(t *testing.T) {
	s, _ := testSession(t)
	s.openTodos()

	if s.workOpen || !strings.Contains(s.mouse.toast, "No list yet") {
		t.Errorf("open = %v, notice = %q", s.workOpen, s.mouse.toast)
	}

	writeLive(t, `{"todos":[{"content":"a"}]}`)
	s.openTodos()

	if !s.workOpen || s.page() != pageTodos || !s.workKey("\x1b[116;6u") || s.workOpen {
		t.Error("ctrl+shift+t does not open and close the page")
	}
}
