// Package chat paints the transcript: a top-anchored list of messages, thinking boxes and tool cards.
package chat

import (
	"maps"
	"slices"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

// entry is one node of the transcript with its rendering at the width it was last drawn at.
type entry struct {
	id    string
	node  fe.Node
	width int
	lines []string
	// clicks are the rows of lines that toggle the entry when clicked.
	clicks []int
}

// Chat is the transcript list. The zero value is ready; it is not safe for concurrent use, so the session's lock guards
// it.
type Chat struct {
	entries                []entry
	expanded               map[string]bool
	startupOver            bool            // FinishStartup ran; notices mounted from now on draw
	banners                map[string]bool // ids of the notices mounted during startup, which stay hidden
	palette                style.Palette
	theme                  *fe.Theme
	md                     style.Markdown
	footer                 fe.Footer
	working                string // the indicator row under the last message while PiG works, "" when idle
	view                   viewport
	hover                  string // id of the entry under the pointer
	toolRows, thinkingRows int    // rows a card and a thinking box show collapsed; 0 is the default
	look                   Look
	levels                 map[string]int // compact tool cards the user stepped, by entry id
	spinner                string         // glyph of a running tool call

	total, height int      // size of the last render, which scrolling needs
	top           int      // first row drawn by the last render
	targets       []string // per row of the whole list: the entry a click there toggles, or ""
}

// FinishStartup closes the startup banner: the notices mounted so far stay hidden, while notices mounted later, such
// as PiG's command output, warnings and errors, draw even before the first message. Only the first call records the
// startup notices.
func (c *Chat) FinishStartup() {
	if c.startupOver {
		return
	}

	if c.banners == nil {
		c.banners = map[string]bool{}
	}

	for _, e := range c.entries {
		if isNotice(e.node) {
			c.banners[e.id] = true
		}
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

// SetSpinner sets the glyph of running tool calls; cards that show it are drawn again when it changes.
func (c *Chat) SetSpinner(glyph string) {
	if glyph == c.spinner {
		return
	}

	c.spinner = glyph

	for i := range c.entries {
		if card, ok := c.entries[i].node.(fe.ToolCard); ok && c.isCompact(card) &&
			(card.Status == fe.ToolPending || card.Status == fe.ToolRunning) {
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
			return c.startupOver && !c.banners[e.id] && !blankLines(n)
		case fe.Toast:
			return false
		default:
			return true
		}
	})
}

// hidden reports whether e stays out of the list: PiG's startup lines (before FinishStartup and the ones recorded
// then), blank lines before anything has drawn, and toasts until the transcript has something else drawing.
func (c *Chat) hidden(e entry, drawing bool) bool {
	switch n := e.node.(type) {
	case fe.Lines:
		return !c.startupOver || c.banners[e.id] || (blankLines(n) && !drawing)
	case fe.Toast:
		return !c.Started() || c.banners[e.id]
	default:
		return false
	}
}

// blankLines reports whether a notice draws nothing but blank rows; PiG mounts one as a spacer before a message.
func blankLines(n fe.Lines) bool {
	for _, line := range n.Lines {
		if strings.TrimSpace(ansi.Strip(line)) != "" {
			return false
		}
	}

	return true
}
