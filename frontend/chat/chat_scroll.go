package chat

import (
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

// viewport is the scroll position of the list. The zero value follows the bottom.
type viewport struct {
	offset   int  // first visible row while detached
	detached bool // set when the user scrolls up, cleared on reaching the bottom
}

func maxOffset(total, height int) int {
	return max(0, total-height)
}

// top is the first visible row of a list of total rows shown in height rows.
func (v *viewport) top(total, height int) int {
	limit := maxOffset(total, height)
	if !v.detached {
		return limit
	}

	return min(max(v.offset, 0), limit)
}

// scroll moves the view by delta rows; reaching the bottom starts following again.
func (v *viewport) scroll(delta, total, height int) {
	limit := maxOffset(total, height)
	next := min(max(v.top(total, height)+delta, 0), limit)

	v.offset = next
	v.detached = next < limit
}

// Scroll moves the view by delta rows; a negative delta scrolls up and leaves follow mode.
func (c *Chat) Scroll(delta int) {
	c.view.scroll(delta, c.total, c.height)
}

// Top is the list row shown on the first row of the last render.
func (c *Chat) Top() int { return c.top }

// withScrollbar pads rows to width and appends the scrollbar cell of each row.
func (c *Chat) withScrollbar(rows []string, width, top int) []string {
	cells := style.Scrollbar{Total: c.total, View: c.height, Offset: top, Track: len(rows)}.Cells(c.palette, false)
	out := make([]string, len(rows))

	for i, row := range rows {
		out[i] = style.Scrollbar{}.Append(ansi.Truncate(row, width, ""), width, cells[i])
	}

	return out
}
