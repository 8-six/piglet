package frontend

import (
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/corestate"
)

// longTodos is a list of n to-dos with the one at current in progress.
func longTodos(n, current int) []corestate.Task {
	tasks := make([]corestate.Task, n)
	for i := range tasks {
		tasks[i].Content = "step " + strconv.Itoa(i) + "."
	}

	tasks[current].Status = todoInProgress

	return tasks
}

func TestTodoPage_ScrollsFromTheItemInProgress(t *testing.T) {
	s, _ := testSession(t)
	s.live.state.Tasks = longTodos(30, 15)
	s.openPage(pageTodos)

	card := func() string { return ansi.Strip(strings.Join(s.workCard(60), "\n")) }

	if got := card(); !strings.Contains(got, "⋯ step 15.") || !strings.Contains(got, "↑ 11 more") {
		t.Errorf("opened at\n%s", got)
	}

	for _, tt := range []struct{ input, want string }{
		{"\x1b[H", "step 0."},
		{"\x1b[B", "↑ 1 more"},
		{"\x1b[6~", "↑ 9 more"},
		{"\x1b[5~", "↑ 1 more"},
		{"\x1b[F", "step 29."},
		{"\x1b[A", "↓ 1 more"},
		{"g", "step 0."},
		{"j", "↑ 1 more"},
		{" ", "↑ 9 more"},
		{"k", "↑ 8 more"},
		{"G", "step 29."},
	} {
		if !s.workKey(tt.input) {
			t.Fatalf("%q was not taken", tt.input)
		}

		if got := card(); !strings.Contains(got, tt.want) {
			t.Errorf("after %q the page lacks %q:\n%s", tt.input, tt.want, got)
		}
	}

	if hints := s.workHints(); hints[0].Desc != "scroll" {
		t.Errorf("hints = %+v", hints)
	}

	for _, input := range []string{"q", "\x04", "\x03"} {
		s.openPage(pageTodos)

		if !s.workKey(input) || s.workOpen {
			t.Errorf("%q did not close the page", input)
		}
	}
}

func TestWorkRoom_FitsAShortTerminal(t *testing.T) {
	s, _ := testSession(t)
	s.rows = 15
	s.live.state.Tasks = longTodos(30, 15)
	s.openPage(pageTodos)
	_ = s.paint()

	text := ansi.Strip(strings.Join(s.painted, "\n"))
	for _, want := range []string{"To-dos", "more", "step 15.", "mode default"} {
		if !strings.Contains(text, want) {
			t.Errorf("the screen lacks %q:\n%s", want, text)
		}
	}
}

func TestFlushWheel_ScrollsTheWorkPage(t *testing.T) {
	s, _ := testSession(t)
	s.live.state.Tasks = longTodos(30, 0)
	s.openPage(pageTodos)
	_ = s.paint()
	s.mouse.wheelAt = mousePoint{Row: s.vgeo.composer.Y + 1, Col: s.vgeo.composer.X + 1}
	s.mouse.wheel.Add(2)
	s.flushWheel()

	if s.workTop != 2 {
		t.Errorf("top = %d", s.workTop)
	}
}
