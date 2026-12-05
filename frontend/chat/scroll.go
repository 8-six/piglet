package chat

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
