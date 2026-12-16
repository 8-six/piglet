package dialog

import (
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

// Overlay draws an extension's component in area. A fullscreen or non-capturing one is drawn as it came; any other
// sits in the dialog frame at its anchor, at most as wide as the area's column.
func Overlay(palette style.Palette, o fe.Overlay, area Area) Block {
	if o.Fullscreen {
		return Block{Lines: o.Lines}
	}

	if o.NonCapturing {
		x, y := Place(o.Anchor, area, o.Width, len(o.Lines))

		return Block{Lines: o.Lines, X: x, Y: y}
	}

	width := min(area.W, max(o.Width, widest(o.Lines))+BorderCells)
	lines := Render(palette, width, Frame{Parts: o.Lines})
	x, y := Place(o.Anchor, area, width, len(lines))

	return Block{Lines: lines, X: x, Y: y}
}

func widest(lines []string) int {
	most := 0
	for _, line := range lines {
		most = max(most, ansi.StringWidth(line))
	}

	return most
}
