package dialog

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/editor"
	"github.com/8-six/pig-crush/frontend/keys"
	"github.com/8-six/pig-crush/frontend/style"
)

func TestBindingsCoverKeymap(t *testing.T) {
	for name := range bindings {
		if name == keys.PageDown || name == keys.End || name == keys.Down || name == keys.Right {
			continue // listed together with PageUp, Home, Up and Left
		}

		if !Documented(name) {
			t.Errorf("keymap key %d has no line in Bindings", name)
		}
	}

	for _, action := range []editor.Action{
		editor.DeleteWordBack, editor.DeleteWordForward, editor.DocStart, editor.DocEnd, editor.Undo, editor.Redo,
	} {
		found := false

		for _, b := range Bindings {
			found = found || b.Action == action
		}

		if !found {
			t.Errorf("editor action %d has no line in Bindings", action)
		}
	}
}

func TestKeysLinesColumns(t *testing.T) {
	var palette style.Palette

	tests := []struct {
		name  string
		width int
		two   bool
	}{
		{"wide", 90, true},
		{"narrow", 40, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines := KeysLines(palette, Bindings, tt.width)
			assertKeysText(t, lines)

			for _, line := range lines {
				if w := ansi.StringWidth(line); w != tt.width {
					t.Fatalf("row width = %d, want %d: %q", w, tt.width, ansi.Strip(line))
				}
			}

			if two := len(lines) < len(Bindings); two != tt.two {
				t.Errorf("two columns = %v, want %v (%d rows)", two, tt.two, len(lines))
			}
		})
	}
}

func assertKeysText(t *testing.T, lines []string) {
	t.Helper()

	joined := ansi.Strip(strings.Join(lines, "\n"))

	for _, want := range []string{"Editing", "Navigation", "Overlays", "Mouse", "Session", "ctrl+j", "keybinds"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestKeysViewScrolls(t *testing.T) {
	var (
		palette style.Palette
		view    KeysView
	)

	block := view.Render(palette, 80, 12)
	if view.total <= view.view {
		t.Fatalf("expected overflow, total %d view %d", view.total, view.view)
	}

	view.Bottom()
	view.Scroll(5)

	if view.offset != view.total-view.view {
		t.Errorf("offset = %d, want %d", view.offset, view.total-view.view)
	}

	view.Render(palette, 80, 12)

	if len(block.Lines) > 12 {
		t.Errorf("block is %d rows in 12", len(block.Lines))
	}
}
