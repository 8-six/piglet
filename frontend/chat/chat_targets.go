package chat

// Target is the entry a click on row of the last render toggles, if any.
func (c *Chat) Target(row int) (id string, ok bool) {
	at := c.top + row
	if at < 0 || at >= len(c.targets) || c.targets[at] == "" {
		return "", false
	}

	return c.targets[at], true
}

// SetHover marks the entry under the pointer, "" for none, and reports whether that changed what is drawn.
func (c *Chat) SetHover(id string) bool {
	if id == c.hover {
		return false
	}

	for i := range c.entries {
		if c.entries[i].id == id || c.entries[i].id == c.hover {
			c.entries[i].lines = nil
		}
	}

	c.hover = id

	return true
}

// Toggle expands or collapses a tool card or thinking box by node id.
func (c *Chat) Toggle(id string) {
	if c.toggleCompact(id) {
		return
	}

	if c.expanded == nil {
		c.expanded = map[string]bool{}
	}

	c.expanded[id] = !c.expanded[id]

	for i := range c.entries {
		if c.entries[i].id == id {
			c.entries[i].lines = nil
		}
	}
}
