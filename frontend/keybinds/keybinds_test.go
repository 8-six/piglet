package keybinds

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

func TestViewScrolls(t *testing.T) {
	var (
		palette style.Palette
		view    View
	)

	block := view.Render(palette, area(80, 12))
	if view.Total() <= view.Rows() {
		t.Fatalf("expected overflow, total %d view %d", view.Total(), view.Rows())
	}

	if len(block.Lines) > 12 {
		t.Errorf("block is %d rows in 12", len(block.Lines))
	}

	view.Bottom()
	view.Scroll(5)

	if view.Offset() != view.Total()-view.Rows() {
		t.Errorf("offset = %d, want %d", view.Offset(), view.Total()-view.Rows())
	}

	text := ansi.Strip(strings.Join(view.Render(palette, area(80, 12)).Lines, "\n"))
	if !strings.Contains(text, "ctrl+z") || !strings.Contains(text, "100%") || !strings.Contains(text, "esc close") {
		t.Errorf("the last page lacks the last binding, the progress or the footer:\n%s", text)
	}

	view.Open()

	if view.Offset() != 0 {
		t.Errorf("offset = %d after Open, want 0", view.Offset())
	}
}

// area is a test pane width cells wide and rows tall, set at the left edge.
func area(w, h int) dialog.Area { return dialog.Area{W: w, Rows: h} }
