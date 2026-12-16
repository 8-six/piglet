package skills

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

func TestViewScrollsAndFits(t *testing.T) {
	var md style.Markdown

	var view View

	body := strings.Repeat("line of text\n\n", 40)
	view.Open("demo", []Field{{"name", "demo"}, {"description", strings.Repeat("long ", 60)}}, body)

	block := view.Render(style.Palette{}, &md, nil, area(200, 40))
	width, height := dialog.Size(area(200, 40))

	if width != dialog.MaxViewerWidth || height != 32 || len(block.Lines) != height {
		t.Fatalf("size = %dx%d with %d rows, want %dx32", width, height, len(block.Lines), dialog.MaxViewerWidth)
	}

	for _, line := range block.Lines {
		if got := ansi.StringWidth(line); got != width {
			t.Fatalf("row is %d cells, want %d: %q", got, width, line)
		}
	}

	first := ansi.Strip(strings.Join(block.Lines, "\n"))
	if !strings.Contains(first, "name") || !strings.Contains(first, "esc close") {
		t.Errorf("viewer lacks the table or the help line:\n%s", first)
	}

	view.Page(1)

	scrolled := ansi.Strip(strings.Join(view.Render(style.Palette{}, &md, nil, area(200, 40)).Lines, "\n"))
	if strings.Contains(scrolled, "description") || scrolled == first {
		t.Errorf("a page down did not scroll the table away:\n%s", scrolled)
	}

	if !strings.Contains(scrolled, "%") {
		t.Errorf("a scrolled viewer shows no progress:\n%s", scrolled)
	}
}

func TestOpenResetsTheScroll(t *testing.T) {
	var md style.Markdown

	var view View

	view.Open("a", nil, strings.Repeat("x\n\n", 80))
	view.Render(style.Palette{}, &md, nil, area(80, 20))
	view.Bottom()
	view.Open("b", nil, "short")

	if view.Offset() != 0 {
		t.Errorf("offset = %d after Open, want 0", view.Offset())
	}

	view.Render(style.Palette{}, &md, nil, area(80, 20))
	view.Reset()

	if view.cache != nil {
		t.Error("Reset kept the rendered content")
	}
}

// area is a test pane width cells wide and rows tall, set at the left edge.
func area(w, h int) dialog.Area { return dialog.Area{W: w, Rows: h} }
