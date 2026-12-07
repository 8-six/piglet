package ctxwindow

import (
	"github.com/8-six/pig-crush/frontend/prune"
	"github.com/8-six/pig-crush/frontend/style"
)

// ShowPruning scrolls the next Render to the Pruning section, which the Pruning command of ctrl+p asks for.
func (v *View) ShowPruning() { v.jump = true }

// addPruning ends the page with the Pruning section, after a blank line, and notes where it starts.
func (v *View) addPruning(palette style.Palette, text int, layout *pageLayout) {
	if v.Prune == nil {
		return
	}

	lines := prune.Lines(palette, *v.Prune, v.Now, text)
	if len(lines) == 0 {
		return
	}

	layout.lines = append(layout.lines, "")
	layout.pruneAt = len(layout.lines)
	layout.lines = append(layout.lines, lines...)
}
