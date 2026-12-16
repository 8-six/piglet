package dialog

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestFitViewReservesFrameRows(t *testing.T) {
	for _, height := range []int{6, 10, 20} {
		view := FitView(100, height)

		parts := make([]string, view)
		for i := range parts {
			parts[i] = "body"
		}

		lines := Render(style.Palette{}, 20, Frame{Title: "Title", Parts: parts, Help: "close"})
		if len(lines) != height || !strings.Contains(ansi.Strip(lines[len(lines)-2]), "close") {
			t.Errorf("height %d: got %d rows: %q", height, len(lines), lines)
		}
	}
}

func TestFitViewShrinksToAShortBody(t *testing.T) {
	if got := FitView(3, 40); got != 3 {
		t.Errorf("FitView(3, 40) = %d, want 3: a short body makes a short dialog", got)
	}

	if got := FitView(10, 2); got != 1 {
		t.Errorf("FitView(10, 2) = %d, want at least one row", got)
	}
}

func TestSize(t *testing.T) {
	tests := []struct {
		columns, rows, wantW, wantH int
	}{
		{200, 40, MaxViewerWidth, 32},
		{100, 50, 80, 40},
		{20, 10, 16, 8},
	}

	for _, tt := range tests {
		if w, h := Size(area(tt.columns, tt.rows)); w != tt.wantW || h != tt.wantH {
			t.Errorf("Size(%d, %d) = %dx%d, want %dx%d", tt.columns, tt.rows, w, h, tt.wantW, tt.wantH)
		}
	}
}

func TestScrollInfo(t *testing.T) {
	var palette style.Palette

	if got := ScrollInfo(palette, 0, 10, 10); got != "" {
		t.Errorf("ScrollInfo with everything shown = %q, want empty", got)
	}

	if got := ansi.Strip(ScrollInfo(palette, 10, 10, 40)); got != "50%" {
		t.Errorf("ScrollInfo = %q, want 50%%", got)
	}
}

// area is a test pane w cells wide and h rows tall, set at the left edge.
func area(w, h int) Area { return Area{W: w, Rows: h} }
