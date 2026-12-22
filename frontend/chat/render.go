package chat

import (
	"regexp"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/style"
)

// blankLines reports whether a notice draws nothing but blank rows; PiG mounts one as a spacer before a message.
func blankLines(n fe.Lines) bool {
	for _, line := range n.Lines {
		if strings.TrimSpace(ansi.Strip(line)) != "" {
			return false
		}
	}

	return true
}

// painter paints text in a token: the palette's Fg, or its hover shift.
type painter func(style.Token, string) string

// Levels of a compact tool card: the header alone, the body cut to the row limit, the whole body.
const (
	levelHeader = iota
	levelCut
	levelFull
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
		if c.welcoming { // the welcome sits on the composer, one blank row above it
			pad := make([]string, max(0, height-len(visible)-1), height)

			return append(pad, visible...)
		}

		return visible
	}

	return c.withScrollbar(visible, width, top)
}

// statusBg is Pi's background for a tool result in the card's status: green when it worked, red when it failed.
func statusBg(card fe.ToolCard) style.Token {
	// A status maps to a few of the colours.
	//exhaustive:ignore
	switch style.Status(toolStatus(card)).Token {
	case style.Success:
		return style.SuccessMostSubtle
	case style.Error:
		return style.DestructiveSubtle
	default:
		return style.BgLessVisible
	}
}

var imageToken = regexp.MustCompile(regexp.QuoteMeta(style.ImageIcon) + `\x{a0}image\x{a0}#\d+`)

// rows is every row of the list, one blank row between items, and the entry each row toggles.
//
//nolint:cyclop,gocognit // one walk builds the visible rows and their click targets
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

	drawing := false

	for i := range c.entries {
		if c.hidden(c.entries[i], drawing) || c.spacesNotice(i) {
			continue // Crush has no startup banner: PiG's logo, help, resource lists and warnings stay out
		}

		block := c.cached(&c.entries[i], width)

		if n, ok := c.entries[i].node.(fe.Lines); ok && blankLines(n) {
			if len(rows) > 0 { // PiG's spacer before a message: one blank row, so turns stand two rows apart
				rows = append(rows, "")
				targets = append(targets, "")
			}

			continue
		}

		add(block, c.entries[i].id, c.entries[i].clicks)

		if len(block) > 0 {
			drawing = true
		}

		if turn, ok := c.entries[i].node.(fe.AssistantTurn); ok && c.endsPrompt(i) {
			add(c.turnFooter(turn.TurnUsage, width), "", nil)
		}
	}

	if c.working != "" {
		add([]string{strings.Repeat(" ", messagePad) + c.working}, "", nil)
	}

	c.welcoming = len(rows) == 0

	if len(rows) == 0 {
		rows = c.welcome(width)
	}

	return rows, targets
}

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
		return c.thinkingLines(id, n, width, 0)
	case fe.ToolCard:
		return c.toolLines(id, n, width)
	case fe.AssistantTurn:
		return c.turnLines(id, n, width)
	case fe.Lines:
		return c.noticeLines(n, width)
	case fe.Toast:
		return c.toastLines(n, width)
	default:
		return nil
	}
}

// withScrollbar pads rows to width and appends the scrollbar cell of each row.
func (c *Chat) withScrollbar(rows []string, width, top int) []string {
	cells := style.Scrollbar{Total: c.total, View: c.height, Offset: top, Track: len(rows)}.Cells(c.palette, false)
	if top+c.height >= c.total { // the bar shows only once the view leaves the bottom
		cells = nil
	}

	out := make([]string, len(rows))

	for i, row := range rows {
		cell := " "
		if i < len(cells) {
			cell = cells[i]
		}

		out[i] = style.Scrollbar{}.Append(ansi.Truncate(row, width, ""), width, cell)
	}

	return out
}
