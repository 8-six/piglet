package ctxwindow

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestScrollStaysInRange(t *testing.T) {
	v := viewOf("off")
	v.Render(style.Palette{}, area(140, 14), -1)

	v.Scroll(-5)

	if v.Offset() != 0 {
		t.Errorf("offset = %d after scrolling above the top, want 0", v.Offset())
	}

	v.Bottom()

	if want := v.Total() - v.Rows(); v.Offset() != want || want <= 0 {
		t.Errorf("offset = %d at the bottom, want %d (a page taller than the view)", v.Offset(), want)
	}

	v.Scroll(10)

	if v.Offset() != v.Total()-v.Rows() {
		t.Errorf("offset = %d after scrolling below the end, want %d", v.Offset(), v.Total()-v.Rows())
	}

	v.Top()

	if v.Offset() != 0 {
		t.Errorf("offset = %d at the top, want 0", v.Offset())
	}
}

func TestPageMovesOneViewLessARow(t *testing.T) {
	v := viewOf("off")
	v.Render(style.Palette{}, area(140, 14), -1)

	v.Page(1)

	if want := min(v.Rows()-1, v.Total()-v.Rows()); v.Offset() != want || want <= 0 {
		t.Errorf("offset = %d after a page, want %d", v.Offset(), want)
	}
}

func TestFocusedRowScrollsIntoView(t *testing.T) {
	v := viewOf("off")
	v.Render(style.Palette{}, area(140, 12), -1)

	for range 3 {
		v.Key("\x1b[B")
	}

	out := plain(v.Render(style.Palette{}, area(140, 12), -1))

	if !strings.Contains(out, "Auto-compact buffer") || v.Offset() == 0 {
		t.Errorf("the focused row is out of view (offset %d)\n%s", v.Offset(), out)
	}
}
