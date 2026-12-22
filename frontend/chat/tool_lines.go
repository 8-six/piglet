package chat

import (
	"cmp"
	"fmt"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/style"
)

const (
	toolBash        = "bash"
	toolAsk         = "ask"
	todoCompleted   = "completed"
	toolTodo        = "todo"
	toolAgent       = "agent"
	toolGoal        = "goal"
	toolRecall      = "recall"
	toolLegacyAgent = "crush_agent"
	agentTitle      = "Agent"
)

// toolLines draws a header, its arguments in full mode, and the output on a faint block.
func (c *Chat) toolLines(id string, card fe.ToolCard, width int) []string {
	c.bodyBg = statusBg(card)

	return c.mixTool(id, card, width)
}

// fgFor is the painter for a card's text: shifted while the pointer is on the card.
func (c *Chat) fgFor(id string) painter {
	if c.hover == id {
		return c.palette.FgHover
	}

	return c.palette.Fg
}

// clickRows are the rows of a drawn entry that toggle it: a tool card's header, and any expand hint.
func clickRows(node fe.Node, lines []string) []int {
	var rows []int

	card, isCard := node.(fe.ToolCard)
	if isCard { // the whole panel toggles a mixed-look card
		for i := range lines {
			rows = append(rows, i)
		}

		return rows
	}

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

var toolStatusNames = map[fe.ToolStatus]string{ //nolint:gochecknoglobals // read-only mapping
	fe.ToolDone: "done", fe.ToolError: "failed", fe.ToolCancelled: "paused",
	fe.ToolPending: statusRunning, fe.ToolRunning: statusRunning,
}

// askDismissed is the result the ask tool returns when the user dismisses its dialog; the call itself succeeded, so
// the card shows the warning status rather than done.
const askDismissed = "The user dismissed the questions without answering."

// toolStatus names the real status of a tool card: the call's status, except a dismissed ask and a blocked goal,
// which warn.
func toolStatus(card fe.ToolCard) string {
	if card.Status == fe.ToolDone {
		body := strings.TrimSpace(ansi.Strip(strings.Join(toolBody(card), "\n")))

		if card.Name == toolAsk && strings.HasPrefix(body, askDismissed) {
			return "dismissed"
		}

		if card.Name == toolGoal && (card.Arguments["action"] == "blocked" ||
			strings.HasPrefix(strings.TrimSpace(ansi.Strip(card.Output)), "Goal paused as blocked:")) {
			return "blocked"
		}
	}

	if name := toolStatusNames[card.Status]; name != "" {
		return name
	}

	return statusRunning
}

// toolBody is the rows as plain text: the result a tool's renderer drew (truffle-core's bodies) when there is
// one, else PiG's output. Tabs and carriage returns are resolved and no trailing blank row is kept.
func toolBody(card fe.ToolCard) []string {
	result := card.Result
	if card.Name == toolBash {
		result = bashResult(card)
	}

	text := cmp.Or(strings.Join(result, "\n"), card.Output)
	text = strings.NewReplacer("\r\n", "\n", "\r", "", "\t", "    ").Replace(text)
	text = strings.TrimRight(text, "\n ")

	if text == "" {
		return nil
	}

	return strings.Split(text, "\n")
}

// bashResult removes PiG's timing footer only when the preceding rows match the complete output.
func bashResult(card fe.ToolCard) []string {
	rows := card.Result

	output := strings.TrimRight(strings.ReplaceAll(card.Output, "\r", ""), "\n")
	if output == "" || len(rows) < 3 {
		return rows
	}

	lines := strings.Split(output, "\n")
	if len(rows) != len(lines)+2 || strings.TrimSpace(ansi.Strip(rows[len(lines)])) != "" ||
		!strings.HasPrefix(strings.TrimSpace(ansi.Strip(rows[len(lines)+1])), "Took ") {
		return rows
	}

	for i, line := range lines {
		if strings.TrimRight(ansi.Strip(rows[i]), " ") != strings.TrimRight(line, " ") {
			return rows
		}
	}

	return rows[:len(lines)]
}

const (
	collapsedLines = 10 // Crush's responseContextHeight

	hiddenFormat    = style.Ellipsis + " %d more lines " + style.DetailSeparator + " space to expand"
	mixHiddenFormat = "+%d lines · ctrl+o to expand"
)

// collapse keeps the first limit lines of a block that is longer than limit+1; hiding a single line would save no room.
func collapse(lines []string, limit int) (kept []string, hidden int) {
	if len(lines) <= limit+1 {
		return lines, 0
	}

	return lines[:limit], len(lines) - limit
}

// collapseTail is collapse keeping the last limit lines.
func collapseTail(lines []string, limit int) (kept []string, hidden int) {
	if len(lines) <= limit+1 {
		return lines, 0
	}

	return lines[len(lines)-limit:], len(lines) - limit
}

func hiddenHint(hidden int) string {
	return fmt.Sprintf(mixHiddenFormat, hidden)
}
