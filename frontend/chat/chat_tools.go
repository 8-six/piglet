package chat

import (
	"slices"
	"strings"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

// hintMark tags the hint row inside toolLines so it can be painted on its own.
const hintMark = "\x00"

// clickMarker is the text every expand hint carries.
const clickMarker = "[click or space to expand]"

const (
	toolBash        = "bash"
	toolTodo        = "todo"
	toolAgent       = "agent"
	toolLegacyAgent = "crush_agent"
	agentTitle      = "Agent"
)

// toolLines draws a header, its arguments in full mode, and the output on a faint block.
func (c *Chat) toolLines(id string, card fe.ToolCard, width int) []string {
	if c.isCompact(card) {
		return c.compactLines(id, card, width)
	}

	inner := max(1, width-messagePad)
	fg := c.fgFor(id)

	lines := []string{c.toolHeader(card, inner, fg)}
	if c.look.Full {
		lines = append(lines, argumentRows(card.Name, card.Arguments, inner, fg)...)
	}

	body := toolBody(card)
	if len(body) == 0 {
		return prefixed(lines, strings.Repeat(" ", messagePad))
	}

	if !c.expanded[id] && !card.Expanded {
		kept, hidden := collapse(body, limit(c.toolRows))
		if hidden > 0 {
			body = append(slices.Clone(kept), hintMark+hiddenHint(hidden))
		}
	}

	lines = append(lines, "")
	blockWidth := max(1, inner-messagePad)

	for _, row := range body {
		if text, isHint := strings.CutPrefix(row, hintMark); isHint {
			row = fit(" "+text, blockWidth)
			lines = append(lines, strings.Repeat(" ", messagePad)+c.hint(row, blockWidth, fg))

			continue
		}

		row = fit(" "+row, blockWidth)
		lines = append(lines, strings.Repeat(" ", messagePad)+c.box(style.FgSubtle, row, blockWidth))
	}

	return prefixed(lines, strings.Repeat(" ", messagePad))
}

// fit cuts row to width with an ellipsis, unless only trailing blanks (a renderer's padding) overflow.
func fit(row string, width int) string {
	if ansi.StringWidth(strings.TrimRight(ansi.Strip(row), " ")) <= width {
		return ansi.Truncate(row, width, "")
	}

	return ansi.Truncate(row, width, style.Ellipsis)
}

// fgFor is the painter for a card's text: shifted while the pointer is on the card.
func (c *Chat) fgFor(id string) painter {
	if c.hover == id {
		return c.palette.FgHover
	}

	return c.palette.Fg
}

func (c *Chat) toolHeader(card fe.ToolCard, width int, fg painter) string {
	prefix := blockHeader(c.toolIcon(card.Status), toolTitle(card.Name), style.Info, fg)
	room := max(0, width-ansi.StringWidth(ansi.Strip(prefix)))
	params := ansi.Truncate(toolParams(card), room, style.Ellipsis)

	return prefix + fg(style.FgSubtle, params)
}

// hint is the expand hint row, on the faint block like the body.
func (c *Chat) hint(row string, width int, fg painter) string {
	filler := strings.Repeat(" ", max(0, width-ansi.StringWidth(row)))

	return c.palette.Bg(style.BgLeastVisible, fg(style.FgSubtle, row)+filler)
}

// clickRows are the rows of a drawn entry that toggle it: a tool card's header, and any expand hint.
func clickRows(node fe.Node, lines []string) []int {
	var rows []int

	card, isCard := node.(fe.ToolCard)
	if isCard && len(toolBody(card)) > 0 {
		rows = append(rows, 0)
	}

	if _, notice := node.(fe.Lines); notice {
		return rows // a skill's expansion comes from PiG's node, not from the list
	}

	for i, line := range lines {
		if i > 0 && strings.Contains(line, clickMarker) {
			rows = append(rows, i)
		}
	}

	return rows
}

func (c *Chat) toolIcon(status fe.ToolStatus) string {
	switch status {
	case fe.ToolDone:
		return c.palette.Fg(style.Success, style.ToolSuccess)
	case fe.ToolError:
		return c.palette.Fg(style.Error, style.ToolError)
	case fe.ToolCancelled:
		return c.palette.Fg(style.FgMoreSubtle, style.StatusDot)
	case fe.ToolPending, fe.ToolRunning:
		fallthrough
	default:
		return c.palette.Fg(style.SuccessMostSubtle, style.StatusDot)
	}
}
