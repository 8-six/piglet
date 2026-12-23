package chat

import (
	"regexp"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"
)

// HandleKey scrolls on PageUp and PageDown and reports whether it took the key; a release of one is taken and ignored.
func (c *Chat) HandleKey(input string) bool {
	key, ok := DecodeKey(input)
	if !ok || key == KeyTop || key == KeyBottom {
		return false
	}

	c.Press(key)

	return true
}

// talks reports a message, card or "!" command.
func talks(node fe.Node) bool {
	lines, ok := node.(fe.Lines)
	if !ok {
		return !isNotice(node)
	}

	_, shell := parseShellRun(lines.Lines)

	return shell
}

// resourceListing identifies PiG's resource sections, which may mount after the input loop starts.
func resourceListing(n fe.Lines) bool {
	const needed = 2 // a header and at least one indented line

	if len(n.Lines) < needed {
		return false
	}

	switch strings.TrimSpace(ansi.Strip(n.Lines[0])) {
	case "[Context]", "[Skills]", "[Prompts]", "[Extensions]", "[Skill warnings]", "[Prompt conflicts]",
		"[Extension issues]", "[Theme conflicts]":
		return strings.HasPrefix(ansi.Strip(n.Lines[1]), "  ")
	default:
		return false
	}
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

// bugHint reports PiG's line under a failed turn that asks for a bug report, a rate limit's too.
func bugHint(n fe.Lines) bool {
	return strings.HasPrefix(strings.TrimSpace(ansi.Strip(strings.Join(n.Lines, " "))), "If this looks like a pig bug")
}

// toggleNotices are PiG's notices after a key that shows or hides part of every card, "Tool output: expanded".
var toggleNotices = regexp.MustCompile(`^(Tool output|Thinking blocks): \S+$`)

// toggleNotice reports whether node is one of toggleNotices.
func toggleNotice(node fe.Node) bool {
	switch n := node.(type) {
	case fe.Lines:
		return ToggleNoticeRow(strings.Join(n.Lines, " "))
	case fe.Toast:
		return ToggleNoticeRow(n.Text) || ToggleNoticeRow(strings.Join(n.Lines, " "))
	default:
		return false
	}
}

// ToggleNoticeRow reports whether a row of the dock is one of toggleNotices, which PiG shows as its status line.
func ToggleNoticeRow(row string) bool {
	return toggleNotices.MatchString(strings.TrimSpace(ansi.Strip(row)))
}

// Scroll moves the view by delta rows; a negative delta scrolls up and leaves follow mode.
func (c *Chat) Scroll(delta int) {
	c.view.scroll(delta, c.total, c.height)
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

// hidden reports whether e is left out: startup lines, leading blanks and early toasts.
func (c *Chat) hidden(e entry, drawing bool) bool {
	if toggleNotice(e.node) { // the change itself shows; the notice would only push the chat up
		return true
	}

	switch n := e.node.(type) {
	case fe.Lines:
		return c.banners[e.id] || c.startupLines(n, drawing)
	case fe.Toast:
		return !c.Started() || c.banners[e.id]
	default:
		return false
	}
}

// startupLines reports whether n is a line PiG writes around the messages. After a drawn message, lines are the
// replayed transcript.
func (c *Chat) startupLines(n fe.Lines, drawing bool) bool {
	starting := !c.startupOver && !drawing && !talks(n)

	return starting || bugHint(n) || resourceListing(n) || (blankLines(n) && !drawing)
}
