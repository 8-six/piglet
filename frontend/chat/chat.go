// Package chat paints the transcript: a top-anchored list of messages, thinking boxes and tool cards.
package chat

import (
	"maps"
	"slices"
	"strings"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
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

// Chat is the transcript list. The zero value is ready; it is not safe for concurrent use, so the session's lock
// guards it.
type Chat struct {
	entries                []entry
	expanded               map[string]bool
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

// Top is the list row shown on the first row of the last render.
func (c *Chat) Top() int { return c.top }

// Target is the entry a click on row of the last render toggles, if any.
func (c *Chat) Target(row int) (id string, ok bool) {
	at := c.top + row
	if at < 0 || at >= len(c.targets) || c.targets[at] == "" {
		return "", false
	}

	return c.targets[at], true
}

// SetWorking sets the indicator row drawn under the last message; "" removes it.
func (c *Chat) SetWorking(row string) { c.working = row }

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

// Scroll moves the view by delta rows; a negative delta scrolls up and leaves follow mode.
func (c *Chat) Scroll(delta int) {
	c.view.scroll(delta, c.total, c.height)
}

// HandleKey scrolls on PageUp and PageDown and reports whether it took the key; a release of one is taken and ignored.
// Home and End keys (ctrl+home, ctrl+end) belong to the editor unless the caller sends them to Press.
func (c *Chat) HandleKey(input string) bool {
	key, ok := DecodeKey(input)
	if !ok || key == KeyTop || key == KeyBottom {
		return false
	}

	c.Press(key)

	return true
}

// Press scrolls for a decoded key: a page, or all the way to the top or the bottom.
func (c *Chat) Press(key Key) {
	page := max(1, c.height-1)

	switch key {
	case KeyPageUp:
		c.Scroll(-page)
	case KeyPageDown:
		c.Scroll(page)
	case KeyTop:
		c.Scroll(-c.total)
	case KeyBottom:
		c.Scroll(c.total)
	default:
	}
}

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

// Started reports whether the transcript holds anything but startup notices.
func (c *Chat) Started() bool {
	return slices.ContainsFunc(c.entries, func(e entry) bool { return !isNotice(e.node) })
}

// toggleCompact steps a compact tool card to its next level and reports whether id was one.
func (c *Chat) toggleCompact(id string) bool {
	for i := range c.entries {
		card, ok := c.entries[i].node.(fe.ToolCard)
		if c.entries[i].id != id || !ok || !c.isCompact(card) {
			continue
		}

		if c.levels == nil {
			c.levels = map[string]int{}
		}

		c.levels[id] = c.nextLevel(id, card)
		c.entries[i].lines = nil

		return true
	}

	return false
}

func (c *Chat) dropRenderings() {
	for i := range c.entries {
		c.entries[i].lines = nil
	}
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

func (c *Chat) drawText(text fe.MarkdownText, width int) []string {
	if strings.TrimSpace(text.Text) == "" {
		return nil
	}

	if text.Role == fe.RoleUser {
		return c.userLines(text.Text, width)
	}

	return c.assistantLines(text.Text, width)
}

func (c *Chat) turnLines(id string, turn fe.AssistantTurn, width int) []string {
	var out []string

	add := func(block []string) {
		if len(block) == 0 {
			return
		}

		if len(out) > 0 {
			out = append(out, "")
		}

		out = append(out, block...)
	}

	thought := false

	for _, part := range turn.Parts {
		if part.Thinking != nil {
			add(c.thinkingLines(id, *part.Thinking, width))

			thought = thought || (!part.Thinking.Streaming && !part.Thinking.Hidden && part.Thinking.Text != "")
		}

		if part.Markdown != nil {
			add(c.drawText(*part.Markdown, width))
		}
	}

	if thought && turn.TurnUsage != nil && turn.TurnUsage.Duration > 0 {
		add(c.thoughtFooter(turn.TurnUsage.Duration))
	}

	add(c.errorLines(turn.TerminalError, width))

	return out
}

// withScrollbar pads rows to width and appends the thumb or track cell of the scrollbar.
func (c *Chat) withScrollbar(rows []string, width, top int) []string {
	height := len(rows)
	thumb := max(1, height*c.height/c.total)
	room := height - thumb
	start := 0

	if limit := maxOffset(c.total, c.height); limit > 0 && room > 0 {
		start = min(room, top*room/limit)
	}

	out := make([]string, height)

	for i, row := range rows {
		cell := c.palette.Fg(style.Separator, style.ScrollbarTrack)
		if i >= start && i < start+thumb {
			cell = c.palette.Fg(style.FgMoreSubtle, style.ScrollbarThumb)
		}

		pad := strings.Repeat(" ", max(0, width-ansi.StringWidth(row)))
		out[i] = ansi.Truncate(row, width, "") + pad + "\x1b[0m" + cell
	}

	return out
}
