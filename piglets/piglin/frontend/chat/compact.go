package chat

import (
	"strconv"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/editor"
	"github.com/8-six/piglin/frontend/style"
)

// spacesNotice reports whether the entry at i is the blank row PiG mounts above a toggle notice, which goes with it.
func (c *Chat) spacesNotice(i int) bool {
	n, ok := c.entries[i].node.(fe.Lines)

	return ok && blankLines(n) && i+1 < len(c.entries) && toggleNotice(c.entries[i+1].node)
}

// isCompact reports whether a card draws as a one-line header.
func (c *Chat) isCompact(card fe.ToolCard) bool {
	return !c.look.Full && compactTools[card.Name]
}

const (
	messagePad = 2   // Crush's MessageLeftPaddingTotal
	maxText    = 120 // widest message text, for readability
)

// textWidth is the width messages wrap at inside a list of the given width.
func textWidth(width int) int {
	return max(1, min(width-messagePad, maxText))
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
		if card.Name == toolBash { // closed, it shows the end of its output already
			return levelFull
		}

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

// diffTail is ` +12 −3`, the added count green and the removed count red; empty for a call with no change.
func (c *Chat) diffTail(sum summary, fg painter) string {
	var out strings.Builder

	if sum.added > 0 {
		// Writes to a [strings.Builder] cannot fail.
		_, _ = out.WriteString(" " + fg(style.Success, "+"+strconv.Itoa(sum.added)))
	}

	if sum.gone > 0 {
		_, _ = out.WriteString(" " + fg(style.Error, style.Minus+strconv.Itoa(sum.gone)))
	}

	return out.String()
}

// chipText swaps the pasted image paths of a user message for tokens the renderer keeps whole.
func (c *Chat) chipText(text string) string {
	if !c.look.ImageBlocks {
		return text
	}

	return editor.ReplaceBlocks(text, editor.Block.Token)
}

// chipLines paints the tokens left in rendered lines as image chips, drawn like the composer's.
func (c *Chat) chipLines(lines []string) []string {
	if !c.look.ImageBlocks {
		return lines
	}

	out := make([]string, len(lines))

	for i, line := range lines {
		out[i] = imageToken.ReplaceAllStringFunc(line, func(token string) string {
			chip := " " + strings.ReplaceAll(token, " ", " ") + " "

			return c.palette.Bg(style.Chip, c.palette.Fg(style.OnPrimary, chip))
		})
	}

	return out
}
