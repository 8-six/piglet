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

// Size is a viewer overlay's width and height in a columns x rows screen: 80% of it, at most MaxViewerWidth wide.
func Size(columns, rows int) (width, height int) {
	width = min(columns, MaxViewerWidth, max(columns*viewerShare/percent, 1))
	height = max(min(rows, viewerChrome+1), rows*viewerShare/percent)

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
