package mouse

import "time"

// MultiClickWindow is how long a press may follow the one before it and still count as its double or triple click.
const MultiClickWindow = 400 * time.Millisecond

const tripleClick = 3

// Clicks counts presses on one cell in quick succession. The zero value is ready.
type Clicks struct {
	last  time.Time
	x, y  int
	count int
}

// Press records a press at now and returns its place in a run: 1, 2 or 3. A fourth press starts over at 1.
func (c *Clicks) Press(now time.Time, x, y int) int {
	again := c.count > 0 && c.count < tripleClick && c.x == x && c.y == y && now.Sub(c.last) <= MultiClickWindow
	if again {
		c.count++
	} else {
		c.count = 1
	}

	c.last, c.x, c.y = now, x, y

	return c.count
}

// Reset forgets the run, as a drag does.
func (c *Clicks) Reset() {
	c.count = 0
}

// Coalescer merges wheel turns that arrive faster than the screen is painted. The zero value is ready.
type Coalescer struct {
	pending int
	armed   bool
}

// Add records a turn and reports whether the caller must schedule a Take; false means one is already scheduled.
func (c *Coalescer) Add(delta int) (schedule bool) {
	c.pending += delta

	if c.armed {
		return false
	}

	c.armed = true

	return true
}

// Take returns the turns recorded since the last Take and re-arms the coalescer.
func (c *Coalescer) Take() int {
	delta := c.pending
	c.pending, c.armed = 0, false

	return delta
}
