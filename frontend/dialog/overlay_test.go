package dialog

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestOverlay(t *testing.T) {
	var palette style.Palette

	lines := []string{"one", "three"}

	t.Run("fullscreen is drawn as it came", func(t *testing.T) {
		b := Overlay(palette, fe.Overlay{Fullscreen: true, Lines: lines}, area(80, 24))
		if len(b.Lines) != 2 || b.X != 0 || b.Y != 0 {
			t.Errorf("block = %+v", b)
		}
	})

	t.Run("non capturing sits at its anchor without a frame", func(t *testing.T) {
		b := Overlay(palette, fe.Overlay{NonCapturing: true, Lines: lines, Width: 5, Anchor: "bottom-right"}, area(80, 24))
		if len(b.Lines) != 2 || b.X != 75 || b.Y != 22 {
			t.Errorf("block = x %d y %d, %d rows", b.X, b.Y, len(b.Lines))
		}
	})

	t.Run("capturing is framed and centred", func(t *testing.T) {
		b := Overlay(palette, fe.Overlay{Lines: lines, Width: 10}, area(80, 24))
		if len(b.Lines) != 4 || ansi.StringWidth(b.Lines[0]) != 12 || b.X != 34 || b.Y != 10 {
			t.Errorf("block = x %d y %d, %d rows, %d cells", b.X, b.Y, len(b.Lines), ansi.StringWidth(b.Lines[0]))
		}
	})

	t.Run("frame grows to the widest line", func(t *testing.T) {
		b := Overlay(palette, fe.Overlay{Lines: []string{"a long line of text"}, Width: 3}, area(80, 24))
		if got := ansi.StringWidth(b.Lines[0]); got != 21 {
			t.Errorf("frame is %d cells, want 21", got)
		}
	})
}
