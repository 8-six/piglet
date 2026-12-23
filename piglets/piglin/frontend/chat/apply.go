package chat

import (
	"maps"
	"slices"

	"github.com/8-six/piglin/extensions/pig-kit/termtext"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/style"
)

// FinishStartup hides the startup notices. Later notices draw.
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
	op.Node = plainNode(op.Node)
	at := slices.IndexFunc(c.entries, func(e entry) bool { return e.id == op.ID })

	if op.Kind != fe.Remove {
		c.noteModel(op.ID, op.Node)
	}

	switch op.Kind {
	case fe.Remove:
		if at >= 0 {
			c.entries = slices.Delete(c.entries, at, at+1)
		}

		delete(c.expanded, op.ID)
		delete(c.models, op.ID)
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

// plainNode is node with the text of the model, the user and the tools free of terminal control sequences.
//
//nolint:ireturn // the SDK's node interface
func plainNode(node fe.Node) fe.Node {
	switch n := node.(type) {
	case fe.MarkdownText:
		n.Text = termtext.Plain(n.Text)

		return n
	case fe.Thinking:
		n.Text = termtext.Plain(n.Text)

		return n
	case fe.ToolCard:
		n.Output = termtext.Plain(n.Output)

		return n
	case fe.AssistantTurn:
		n.Parts = slices.Clone(n.Parts)

		for i, part := range n.Parts { // PiG owns what the parts point to
			if part.Thinking != nil {
				n.Parts[i].Thinking = new(*part.Thinking)
				n.Parts[i].Thinking.Text = termtext.Plain(part.Thinking.Text)
			}

			if part.Markdown != nil {
				n.Parts[i].Markdown = new(*part.Markdown)
				n.Parts[i].Markdown.Text = termtext.Plain(part.Markdown.Text)
			}
		}

		return n
	default:
		return node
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

// SetLimits sets the collapsed rows of tool cards and thinking; 0 is ten.
func (c *Chat) SetLimits(tool, thinking int) {
	if tool == c.toolRows && thinking == c.thinkingRows {
		return
	}

	c.toolRows, c.thinkingRows = tool, thinking
	c.dropRenderings()
}

// SetLook sets image chips and full tool cards.
func (c *Chat) SetLook(look Look) {
	if look == c.look {
		return
	}

	c.look = look
	c.dropRenderings()
}

// Look is the part of the transcript's look the settings choose.
type Look struct {
	ImageBlocks bool   // a pasted image's path shows as a chip
	Full        bool   // tool cards keep their full look instead of the compact header
	Icons       string // the icon set, so that a new one redraws the transcript
}

func limit(set int) int {
	if set <= 0 {
		return collapsedLines
	}

	return set
}

// SetNoModel says whether PiG has no model to talk to.
func (c *Chat) SetNoModel(none bool) { c.noModel = none }

// SetFooter gives the next turns their model and provider.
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

// SetWaiting names the tool waiting for permission.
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

// HostSource is the Toast source of PiG's own notices.
const HostSource = "host"

// Started reports whether anything draws. Blank lines do not count, and of the notices only PiG's own errors after
// startup, such as a message it could not send.
func (c *Chat) Started() bool {
	return slices.ContainsFunc(c.entries, func(e entry) bool {
		switch n := e.node.(type) {
		case fe.Lines:
			return c.startupOver && !c.banners[e.id] && !blankLines(n) && !resourceListing(n)
		case fe.Toast:
			return c.startupOver && !c.banners[e.id] && n.Level == fe.ToastError && n.Source == HostSource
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
