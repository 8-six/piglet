package sidebar

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestTodoRowsUseOneGlyphPerStatus(t *testing.T) {
	tasks := []Task{
		{Content: "pending one", Status: "pending"},
		{Content: "done one", Status: "completed"},
		{Content: "work", Status: "in_progress", ActiveForm: "Working it"},
		{Content: "work no form", Status: "in_progress"},
	}

	rows := plain(TodoRows(palette(), tasks, 60))
	wants := [][2]string{
		{style.TodoPending, "pending one"},
		{style.TodoDone, "done one"},
		{style.TodoInProgress, "Working it"},
		{style.TodoInProgress, "work no form"},
	}

	for i, want := range wants {
		if !strings.HasPrefix(rows[i], want[0]) || !strings.Contains(rows[i], want[1]) {
			t.Errorf("row %d = %q, want glyph %q and title %q", i, rows[i], want[0], want[1])
		}
	}

	if strings.Contains(rows[2], "work") {
		t.Errorf("an in-progress item with a form shows its content: %q", rows[2])
	}
}
