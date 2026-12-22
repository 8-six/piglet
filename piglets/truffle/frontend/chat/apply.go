package chat

import (
	"maps"
	"slices"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/truffle/frontend/style"
)

// FinishStartup closes the startup banner: the notices mounted so far stay hidden, while notices mounted later, such as
// PiG's command output, warnings and errors, draw even before the first message.
func (c *Chat) FinishStartup() {
	if c.startupOver {
		return
	}

	if c.banners == nil {
		c.banners = map[string]bool{}
	}

	// A reopened session replays its transcript during startup: what follows the first message belongs to it.
	for _, e := range c.entries {
		if talks(e.node) {
			break
		}

		c.banners[e.id] = true
	}

	c.startupOver = true
}

// Apply applies one transcript op.
func (c *Chat) Apply(op fe.Op) {
	at := slices.IndexFunc(c.entries, func(e entry) bool { return e.id == op.ID })

	switch op.Kind {
	case fe.Remove:
		if at >= 0 {
			c.entries = slices.Delete(c.entries, at, at+1)
		}

		delete(c.expanded, op.ID)
	case fe.Update:
		if at >= 0 {
			c.entries[at] = entry{id: op.ID, node: op.Node}

			return
		}

		fallthrough
	case fe.Insert:
		if at >= 0 {
			c.entries = slices.Delete(c.entries, at, at+1)
		}

		index := min(max(op.Index, 0), len(c.entries))
		c.entries = slices.Insert(c.entries, index, entry{id: op.ID, node: op.Node})
	default:
	}
}

// SetTheme switches colours; renderings made in other colours are dropped.
func (c *Chat) SetTheme(theme *fe.Theme) {
	palette := style.Resolve(theme)
	if maps.Equal(palette, c.palette) {
		return
	}

	c.palette, c.theme = palette, theme
	c.dropRenderings()
}

// SetLimits sets how many rows a tool card and a thinking box show before they collapse; renderings made with other
// limits are dropped. Zero is the default of ten.
func (c *Chat) SetLimits(tool, thinking int) {
	if tool == c.toolRows && thinking == c.thinkingRows {
		return
	}

	c.toolRows, c.thinkingRows = tool, thinking
	c.dropRenderings()
}

// SetLook sets whether pasted image paths show as chips and whether tool cards keep their full look; renderings made
// with other values are dropped.
func (c *Chat) SetLook(look Look) {
	if look == c.look {
		return
	}

	c.look = look
	c.dropRenderings()
}

// Look is the part of the transcript's look the settings choose.
type Look struct {
	ImageBlocks bool // a pasted image's path shows as a chip
	Full        bool // tool cards keep their full look instead of the compact header
}

func limit(set int) int {
	if set <= 0 {
		return collapsedLines
	}

	return set
}

// SetFooter gives the turn footer its model and provider.
func (c *Chat) SetFooter(footer fe.Footer) {
	c.footer = footer
}

// Footer returns the Footer node, if PiG mounted it in the transcript.
func (c *Chat) Footer() (fe.Footer, bool) {
	for _, e := range c.entries {
		if f, ok := e.node.(fe.Footer); ok {
			return f, true
		}
	}

	return fe.Footer{}, false
}

// SetWorking sets the indicator row drawn under the last message; "" removes it.
func (c *Chat) SetWorking(row string) { c.working = row }

// SetWaiting names the tool whose running call waits on the user's answer to a permission prompt, "" for none; its
// card says so instead of spinning.
func (c *Chat) SetWaiting(tool string) {
	if tool == c.waitingFor {
		return
	}

	c.waitingFor = tool

	for i := range c.entries {
		if card, ok := c.entries[i].node.(fe.ToolCard); ok && running(card) {
			c.entries[i].lines = nil
		}
	}
}

// SetIdle tells whether the agent is at rest; cards of calls without a result are then drawn as interrupted.
func (c *Chat) SetIdle(idle bool) { //nolint:revive // the flag is the state being set
	if idle == c.idle {
		return
	}

	c.idle = idle

	for i := range c.entries {
		card, ok := c.entries[i].node.(fe.ToolCard)
		if ok && (card.Status == fe.ToolPending || card.Status == fe.ToolRunning) {
			c.entries[i].lines = nil
		}
	}
}

// SetSpinner sets the glyph of running tool calls; cards that show it are drawn again when it changes.
func (c *Chat) SetSpinner(glyph string) {
	if glyph == c.spinner {
		return
	}

	c.spinner = glyph

	for i := range c.entries {
		card, ok := c.entries[i].node.(fe.ToolCard)
		running := ok && (card.Status == fe.ToolPending || card.Status == fe.ToolRunning)

		if ok && (running || c.backgroundStatus(card) == statusRunning) {
			c.entries[i].lines = nil
		}
	}
}

// Started reports whether the transcript holds anything that draws: a message, a card, or a line PiG added after
// startup. A blank line does not start the chat; PiG mounts one as a spacer before the first message.
func (c *Chat) Started() bool {
	return slices.ContainsFunc(c.entries, func(e entry) bool {
		switch n := e.node.(type) {
		case fe.Lines:
			return c.startupOver && !c.banners[e.id] && !blankLines(n) && !resourceListing(n)
		case fe.Toast:
			return false
		default:
			return true
		}
	})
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
