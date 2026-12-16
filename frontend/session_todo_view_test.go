package frontend

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/sidebar"
	"github.com/8-six/pig-crush/frontend/style"
)

func todoRender(v *todoView, rows int) string {
	return ansi.Strip(strings.Join(v.Render(style.Palette{}, dialog.Area{W: 100, Rows: rows}).Lines, "\n"))
}

func TestRenderShowsTheListWithItsProgressAndTheSharedFooter(t *testing.T) {
	v := &todoView{Tasks: []sidebar.Task{
		{Content: "read the code", Status: "completed"},
		{Content: "write it", Status: "in_progress", ActiveForm: "writing it"},
		{Content: "test it", Status: "pending"},
	}}

	got := todoRender(v, 40)
	for _, want := range []string{"To-Do", "1 of 3 done", "read the code", "writing it", "test it", "esc close"} {
		if !strings.Contains(got, want) {
			t.Errorf("overlay lacks %q:\n%s", want, got)
		}
	}
}

func TestRenderWithoutAListSaysSo(t *testing.T) {
	if got := todoRender(&todoView{}, 40); !strings.Contains(got, "No list yet") || strings.Contains(got, "done") {
		t.Errorf("empty overlay:\n%s", got)
	}
}

func TestKeysScrollALongListAndEscCloses(t *testing.T) {
	v := &todoView{Tasks: make([]sidebar.Task, 60)}
	for i := range v.Tasks {
		v.Tasks[i] = sidebar.Task{Content: "task", Status: "pending"}
	}

	todoRender(v, 20)

	if closes, taken := v.Key("\x1b[F"); closes || !taken || v.Offset() == 0 {
		t.Errorf("end: closes %v taken %v offset %d", closes, taken, v.Offset())
	}

	if closes, _ := v.Key("\x1b"); !closes {
		t.Error("esc did not close")
	}

	if _, taken := v.Key("\x03"); taken {
		t.Error("ctrl+c was taken from PiG")
	}
}
