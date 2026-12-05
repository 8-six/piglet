package chat

import (
	"slices"
	"strconv"
	"strings"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

// Levels of a compact tool card: the header alone, the body cut to the row limit, the whole body.
const (
	levelHeader = iota
	levelCut
	levelFull
)

// isCompact reports whether a card draws as a one-line header.
func (c *Chat) isCompact(card fe.ToolCard) bool {
	return !c.look.Full && compactTools[card.Name]
}

// level is how much of a compact card shows: errors start cut open, a click steps to the next level.
func (c *Chat) level(id string, card fe.ToolCard) int {
	if card.Expanded {
		return levelFull
	}

	if level, ok := c.levels[id]; ok {
		return level
	}

	if card.Status == fe.ToolError {
		return levelCut
	}

	return levelHeader
}

// nextLevel is the level a click on a compact card leads to; the full level is skipped when the cut hides nothing.
func (c *Chat) nextLevel(id string, card fe.ToolCard) int {
	switch c.level(id, card) {
	case levelHeader:
		return levelCut
	case levelCut:
		if _, hidden := collapse(toolBody(card), limit(c.toolRows)); hidden > 0 {
			return levelFull
		}

		return levelHeader
	default:
		return levelHeader
	}
}

// hintRows is the rows a body adds besides its lines: the gap above it and the hint under it.
const hintRows = 2

// compactLines draws a compact card: the header, and below it the body at the card's level.
func (c *Chat) compactLines(id string, card fe.ToolCard, width int) []string {
	inner := max(1, width-messagePad)
	pad := strings.Repeat(" ", messagePad)
	header := make([]string, 1, 1+len(toolBody(card))+hintRows)
	header[0] = c.compactHeader(id, card, inner)

	body := toolBody(card)
	level := c.level(id, card)

	if len(body) == 0 || level == levelHeader {
		return prefixed(header, pad)
	}

	if level == levelCut {
		if kept, hidden := collapse(body, limit(c.toolRows)); hidden > 0 {
			body = append(slices.Clone(kept), hintMark+hiddenHint(hidden))
		}
	}

	return prefixed(append(header, c.bodyRows(id, body, inner)...), pad)
}

// bodyRows draws body rows on the faint block under a header, after a blank row.
func (c *Chat) bodyRows(id string, body []string, inner int) []string {
	fg := c.fgFor(id)
	blockWidth := max(1, inner-messagePad)
	pad := strings.Repeat(" ", messagePad)
	rows := []string{""}

	for _, row := range body {
		if text, isHint := strings.CutPrefix(row, hintMark); isHint {
			rows = append(rows, pad+c.hint(fit(" "+text, blockWidth), blockWidth, fg))

			continue
		}

		rows = append(rows, pad+c.box(style.FgSubtle, fit(" "+row, blockWidth), blockWidth))
	}

	return rows
}

// compactHeader is `✓ View main.go:1-80 · 80 lines`, with a diff stat after an edit's file.
func (c *Chat) compactHeader(id string, card fe.ToolCard, width int) string {
	fg := c.fgFor(id)
	sum := summarize(card)

	icon := c.toolIcon(card.Status)
	if c.spinner != "" && (card.Status == fe.ToolPending || card.Status == fe.ToolRunning) {
		icon = c.spinner
	}

	head := icon + " " + fg(style.Info, toolTitle(card.Name)) + " "
	room := max(0, width-ansi.StringWidth(ansi.Strip(head)))

	tail := c.diffTail(sum, fg)
	if sum.detail != "" {
		tail += fg(style.FgMoreSubtle, " · "+sum.detail)
	}

	tailWidth := ansi.StringWidth(ansi.Strip(tail))
	target := ansi.Truncate(sum.target, max(0, room-tailWidth), "…")

	return head + fg(style.FgSubtle, target) + tail
}

// diffTail is ` +12 −3`, the added count green and the removed count red; empty for a call with no change.
func (c *Chat) diffTail(sum summary, fg func(style.Token, string) string) string {
	var out strings.Builder

	if sum.added > 0 {
		_, _ = out.WriteString(" " + fg(style.Success, "+"+strconv.Itoa(sum.added)))
	}

	if sum.gone > 0 {
		_, _ = out.WriteString(" " + fg(style.Error, "−"+strconv.Itoa(sum.gone)))
	}

	return out.String()
}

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
