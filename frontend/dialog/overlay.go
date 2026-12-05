package dialog

import (
	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

// Overlay draws an extension's component. A fullscreen or non-capturing one is drawn as it came; any other sits in the
// dialog frame at its anchor.
func Overlay(palette style.Palette, o fe.Overlay, columns, rows int) Block {
	if o.Fullscreen {
		return Block{Lines: o.Lines}
	}

	if o.NonCapturing {
		x, y := Place(o.Anchor, columns, rows, o.Width, len(o.Lines))

		return Block{Lines: o.Lines, X: x, Y: y}
	}

	width := min(columns, max(o.Width, widest(o.Lines))+borderCells)
	lines := Render(palette, width, Frame{Parts: o.Lines})
	x, y := Place(o.Anchor, columns, rows, width, len(lines))

	return Block{Lines: lines, X: x, Y: y}
}

func widest(lines []string) int {
	most := 0
	for _, line := range lines {
		most = max(most, ansi.StringWidth(line))
	}

	return most
}
