package dialog

// Depth is how many pages deep an overlay is: 0 on its first page, one more for each drill-down (a preview, a detail).
// It is the one back mechanism: every overlay with a sub-page embeds it and sends esc to Back. The zero value is the
// first page.
type Depth struct{ level int }

// Push enters a sub-page.
func (d *Depth) Push() { d.level++ }

// Back leaves one sub-page, and reports true when there was none to leave: esc on the first page closes the overlay.
func (d *Depth) Back() (closed bool) {
	if d.level == 0 {
		return true
	}

	d.level--

	return false
}

// Deep reports whether a sub-page shows.
func (d *Depth) Deep() bool { return d.level > 0 }

// Level is how many sub-pages deep the overlay is, 0 on its first page.
func (d *Depth) Level() int { return d.level }

// Reset returns to the first page.
func (d *Depth) Reset() { d.level = 0 }
