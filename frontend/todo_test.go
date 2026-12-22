package frontend

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/livefile"
	"github.com/8-six/truffle/frontend/style"
)

func TestTodoView_DrawsTheListAndItsProgress(t *testing.T) {
	v := todoView{Tasks: []livefile.Task{{Content: "ship", Status: todoCompleted}, {Content: "rest"}}}
	area := dialog.Area{W: 80, Rows: 24}
	text := ansi.Strip(strings.Join(v.Render(style.Palette{}, area).Lines, "\n"))

	if !strings.Contains(text, "1 of 2 done") || !strings.Contains(text, "ship") {
		t.Errorf("list =\n%s", text)
	}

	v.Tasks = nil
	text = ansi.Strip(strings.Join(v.Render(style.Palette{}, area).Lines, "\n"))

	if !strings.Contains(text, "No list yet") || v.progress(style.Palette{}) != "" {
		t.Errorf("empty =\n%s", text)
	}
}

func TestTodoInput_ReadsAndCloses(t *testing.T) {
	s, _ := testSession(t)
	s.openTodo()

	for _, input := range []string{"j", "k", "g", "G", " "} {
		if !s.todoInput(input) || !s.viewerOpen() {
			t.Errorf("%q closed the list or passed it", input)
		}
	}

	if s.todoInput("\x03") || !s.todoInput("q") || s.viewerOpen() {
		t.Error("closing is wrong")
	}
}

func TestToast_ShowsItsLevel(t *testing.T) {
	s, _ := testSession(t)
	s.showLevelToast("a", fe.ToastInfo)
	s.showLevelToast("b", fe.ToastWarning)

	if s.mouse.toast != "b" || s.mouse.toastSeq != 2 {
		t.Errorf("toast = %q", s.mouse.toast)
	}

	for level, want := range map[fe.ToastLevel]string{
		fe.ToastInfo: "info", fe.ToastWarning: "warning", fe.ToastError: "error",
	} {
		if got := toastKind(level); got != want {
			t.Errorf("kind = %q, want %q", got, want)
		}
	}
}
