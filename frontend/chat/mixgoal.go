package chat

// The card of a goal's continuation prompt, which reaches the transcript as a user message: the model reads the whole
// prompt, the user sees what is being worked on and what it has used.

import (
	"strconv"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/format"
	"github.com/8-six/truffle/frontend/style"
)

// goalPromptLead is how the instructions of a continuation prompt start; a message without them is the user's own.
const goalPromptLead = "Continue working toward the goal until it is fully achieved."

// goalPrompt is what a continuation prompt says about its goal.
type goalPrompt struct {
	objective                           string
	turns, maxTurns, tokens, tokenLimit int
}

// parseGoalPrompt reads pig-durable's continuation prompt: the objective, the status, the usage, a blank line and the
// instructions.
func parseGoalPrompt(text string) (goalPrompt, bool) {
	head, instructions, found := strings.Cut(text, "\n\n"+goalPromptLead)
	lines := strings.Split(head, "\n")

	const fields = 3 // status, turns and tokens end the head

	if !found || instructions == "" || len(lines) <= fields {
		return goalPrompt{}, false
	}

	tail := lines[len(lines)-fields:]
	objective, ok := strings.CutPrefix(strings.Join(lines[:len(lines)-fields], " "), "Goal: ")
	turns, maxTurns, turnsOK := usage(tail[1], "Turns: ")
	tokens, tokenLimit, tokensOK := usage(tail[2], "Tokens: ")

	if !ok || !turnsOK || !tokensOK || !strings.HasPrefix(tail[0], "Status: ") {
		return goalPrompt{}, false
	}

	return goalPrompt{
		objective: objective, turns: turns, maxTurns: maxTurns, tokens: tokens, tokenLimit: tokenLimit,
	}, true
}

// usage reads "<label>used/limit".
func usage(line, label string) (used, limit int, ok bool) {
	rest, found := strings.CutPrefix(line, label)
	first, second, cut := strings.Cut(rest, "/")
	used, usedErr := strconv.Atoi(first)
	limit, limitErr := strconv.Atoi(second)

	return used, limit, found && cut && usedErr == nil && limitErr == nil
}

// mixGoal is the prompt's card: "goal  <objective>" on the rail, then the budget used.
func (c *Chat) mixGoal(goal goalPrompt, width int) []string {
	p := c.palette
	f := cardFrame{p: p, state: stateRunning, width: width}
	head := p.Bold(style.ToolTitle, "goal") + "  "
	objective := ansi.Truncate(goal.objective, max(0, f.inner()-ansi.StringWidth(head)), style.Ellipsis)
	used := strconv.Itoa(goal.turns) + "/" + strconv.Itoa(goal.maxTurns) + " turns " + style.DetailSeparator + " " +
		format.Tokens(goal.tokens) + "/" + format.Tokens(goal.tokenLimit) + " tokens"

	return []string{f.row(head + p.Fg(style.Text, objective)), f.row(p.Fg(style.TextMuted, used))}
}

// interrupted reports whether the call was cut off: it has no result, and the agent is neither working nor waiting.
func (c *Chat) interrupted(card fe.ToolCard) bool {
	return c.idle && (card.Status == fe.ToolPending || card.Status == fe.ToolRunning)
}
