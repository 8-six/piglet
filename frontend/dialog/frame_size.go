package dialog

import (
	"strconv"

	"github.com/8-six/pig-crush/frontend/style"
)

const (
	// MaxViewerWidth is the widest a viewer overlay (skill, keybinds) gets, border included.
	MaxViewerWidth = 100

	viewerShare  = 80           // percent of the screen a viewer takes
	viewerChrome = FrameTop + 2 // help line and bottom border follow the body
	percent      = 100
)

// Size is a viewer overlay's width and height in area: 80% of it, at most MaxViewerWidth wide and never wider than the
// area's column.
func Size(area Area) (width, height int) {
	width = min(area.W, MaxViewerWidth, max(area.W*viewerShare/percent, 1))
	height = max(min(area.Rows, viewerChrome+1), area.Rows*viewerShare/percent)

	return width, height
}

// FitView is how many rows of a body of total rows an overlay shows in a screen height tall: all of them when they fit,
// so a short body makes a short dialog, and no more than the screen allows.
func FitView(total, height int) int { return max(1, min(total, height-viewerChrome)) }

// ScrollInfo is the dim "NN%" a scrolled overlay shows beside its title: how far through total rows the last shown row
// is. It is empty when everything fits.
func ScrollInfo(palette style.Palette, offset, view, total int) string {
	if total <= view {
		return ""
	}

	return palette.Fg(style.FgMostSubtle, strconv.Itoa((offset+view)*percent/total)+"%")
}
