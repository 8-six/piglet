package chat

import (
	"strings"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/style"
)

// Render draws the visible rows of a list width cells wide in height rows, plus a scrollbar cell when the list
// overflows. The list starts at the top and follows the bottom until the user scrolls up.
func (c *Chat) Render(width, height int) []string {
	if width <= 0 || height <= 0 {
		return nil
	}

	all, targets := c.rows(width)

	c.total, c.height, c.targets = len(all), height, targets

	top := c.view.top(c.total, height)
	c.top = top
	visible := all[top:min(len(all), top+height)]

	if c.total <= height {
		return visible
	}

	return c.withScrollbar(visible, width, top)
}

// rows is every row of the list, one blank row between items, and the entry each row toggles.
func (c *Chat) rows(width int) (rows, targets []string) {
	add := func(block []string, id string, clicks []int) {
		if len(block) == 0 {
			return
		}

		if len(rows) > 0 {
			rows = append(rows, "")
			targets = append(targets, "")
		}

		start := len(rows)
		rows = append(rows, block...)
		targets = append(targets, make([]string, len(block))...)

		for _, row := range clicks {
			targets[start+row] = id
		}
	}

	started := false

	for i := range c.entries {
		banner := isNotice(c.entries[i].node)
		if banner && !started {
			continue // Crush has no startup banner: PiG's logo, help, resource lists and warnings stay out
		}

		started = started || !banner

		add(c.cached(&c.entries[i], width), c.entries[i].id, c.entries[i].clicks)

		if turn, ok := c.entries[i].node.(fe.AssistantTurn); ok && c.endsPrompt(i) {
			add(c.turnFooter(turn.TurnUsage, width), "", nil)
		}
	}

	if c.working != "" {
		add([]string{strings.Repeat(" ", messagePad) + c.working}, "", nil)
	}

	return rows, targets
}

func isNotice(node fe.Node) bool {
	switch node.(type) {
	case fe.Lines, fe.Toast:
		return true
	default:
		return false
	}
}

// endsPrompt reports whether the turn at index i is the last one before the next prompt: no tool call follows it.
func (c *Chat) endsPrompt(i int) bool {
	if turn, ok := c.entries[i].node.(fe.AssistantTurn); !ok || turn.Streaming {
		return false
	}

	for _, e := range c.entries[i+1:] {
		switch n := e.node.(type) {
		case fe.ToolCard, fe.AssistantTurn:
			return false
		case fe.MarkdownText:
			if n.Role == fe.RoleUser {
				return true
			}
		default:
		}
	}

	return true
}

func (c *Chat) cached(e *entry, width int) []string {
	if e.lines != nil && e.width == width {
		return e.lines
	}

	e.width = width
	e.lines = c.draw(e.id, e.node, width)
	e.clicks = clickRows(e.node, e.lines)

	if e.lines == nil {
		e.lines = []string{}
	}

	return e.lines
}

func (c *Chat) dropRenderings() {
	for i := range c.entries {
		c.entries[i].lines = nil
	}
}

func (c *Chat) draw(id string, node fe.Node, width int) []string {
	switch n := node.(type) {
	case fe.MarkdownText:
		return c.drawText(n, width)
	case fe.Thinking:
		return c.thinkingLines(id, n, width)
	case fe.ToolCard:
		return c.toolLines(id, n, width)
	case fe.AssistantTurn:
		return c.turnLines(id, n, width)
	case fe.Lines:
		return c.noticeLines(n, width)
	case fe.Toast:
		return prefixed(strings.Split(c.palette.Fg(style.FgSubtle, n.Text), "\n"), strings.Repeat(" ", messagePad))
	default:
		return nil
	}
}
