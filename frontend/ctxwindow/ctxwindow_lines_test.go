package ctxwindow

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestListPageHasUsageBeforeTheTable(t *testing.T) {
	out := plain(viewOf("off").Render(style.Palette{}, area(140, 60), -1))

	usage, table := strings.Index(out, "Usage"), strings.Index(out, "System Prompt")
	if usage < 0 || table < usage {
		t.Errorf("Usage header at %d and the table at %d, want the header first\n%s", usage, table, out)
	}
}

func TestEmptyListSaysNoDataYet(t *testing.T) {
	v := &View{}
	v.Open()

	out := plain(v.Render(style.Palette{}, area(100, 30), -1))

	if !strings.Contains(out, "No context data yet") {
		t.Errorf("an empty overlay does not say so\n%s", out)
	}
}

func TestCursorStaysOnARow(t *testing.T) {
	v := viewOf("off")
	v.Cursor = 99

	v.Render(style.Palette{}, area(140, 60), -1)

	if rows := len(v.Data.Rows()); v.Cursor != rows-1 {
		t.Errorf("Cursor = %d, want it clamped to the last of %d rows", v.Cursor, rows)
	}
}
