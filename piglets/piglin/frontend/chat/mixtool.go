package chat

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

// mixPad is the cells before all text of the chat; a mark, such as a card's status or the user's "›", takes the first.
const mixPad = 2

var (
	startedAgent = regexp.MustCompile(`^Started subagent (\S+) \(([^)]+)\)`)
	startedJob   = regexp.MustCompile(`^Started background job (\S+?)\.? Log: (\S+)`)
)

// mixTool draws a tool card.
func (c *Chat) mixTool(id string, card fe.ToolCard, width int) []string {
	f := cardFrame{p: c.palette, state: c.mixState(card), spinner: c.spinner, width: width}
	head := f.head(c.mixHeader(card, f.inner(), f.state))

	if c.hover == id {
		head = c.palette.HoverRow(head, width)
	}

	out := []string{head}

	if diff := c.mixDiff(id, card, f.body()); diff != nil {
		for _, row := range diff {
			out = append(out, f.row(row.paint(c.palette, f.body())))
		}

		return out
	}

	for _, row := range c.mixBody(id, card, f.body()) {
		out = append(out, f.row(row))
	}

	return out
}

// previewRows is how many rows of a command's output a closed card shows.
const previewRows = 5

// pathTools name a file or folder after their name, which the header paints as a link.
var pathTools = map[string]bool{ //nolint:gochecknoglobals // a set
	toolRead: true, toolEdit: true, toolWrite: true, "ls": true,
}

// mixHeader is "edit  path +4 -1  running".
func (c *Chat) mixHeader(card fe.ToolCard, width int, state cardState) string {
	p := c.palette
	target, detail := mixTarget(card)
	word, wordToken := c.stateWord(card, state)

	head := p.Bold(style.Text, strings.ToLower(toolTitle(card.Name))) + "  "

	tail := c.diffTail(summarize(card))

	switch {
	case state == stateDenied:
	case state == stateFailed && (strings.HasPrefix(detail, "exit ") || strings.HasPrefix(detail, "failed")):
		tail += "  " + p.Fg(style.Danger, detail)
		word = ""
	case detail != "":
		tail += "  " + p.Fg(style.TextMuted, detail)
	default:
	}

	if word != "" {
		tail += "  " + p.Fg(wordToken, word)
	}

	room := max(0, width-ansi.StringWidth(head)-ansi.StringWidth(tail))
	target = ansi.Truncate(target, room, style.Ellipsis)

	switch {
	case strings.HasPrefix(target, "$ "):
		target = p.Fg(style.TextMuted, "$ ") + p.Fg(style.Text, strings.TrimPrefix(target, "$ "))
	case pathTools[card.Name]:
		target = p.Fg(style.AccentText, target)
	default:
		target = p.Fg(style.Text, target)
	}

	return head + target + tail
}

// mixTarget is the header's target and detail.
//
//nolint:cyclop,gocognit // one branch per case it draws
func mixTarget(card fe.ToolCard) (target, detail string) {
	sum := summarize(card)
	args := card.Arguments
	plain := func(text string) string { return text }

	switch {
	case card.Name == toolAgent || strings.HasPrefix(card.Name, toolLegacyAgent):
		mode := cmp.Or(scalar(args["subagent_type"]), scalar(args["mode"]))
		desc := scalar(args["description"])

		if mode == "" && desc == "" {
			return plain(agentParams(card)), sum.detail
		}

		if mode == "" {
			return desc, sum.detail
		}

		if desc == "" { // no separator with nothing after it
			return mode, sum.detail
		}

		return mode + " " + style.DetailSeparator + " " + desc, sum.detail
	case card.Name == toolTodo:
		todos, _ := args["todos"].([]any)
		done := 0

		for _, raw := range todos {
			if fields, _ := raw.(map[string]any); fields["status"] == todoCompleted {
				done++
			}
		}

		return strconv.Itoa(done) + " of " + strconv.Itoa(len(todos)) + " done", ""
	case card.Name == toolGoal:
		return scalar(args["action"]), ""
	case card.Name == toolRecall:
		if query := scalar(args["query"]); query != "" {
			return strconv.Quote(query), ""
		}

		return "entry " + scalar(args["id"]), ""
	case card.Name == toolAsk:
		if qs, _ := args["questions"].([]any); len(qs) == 1 {
			fields, _ := qs[0].(map[string]any)

			return scalar(fields["question"]), ""
		} else if len(qs) > 1 {
			return plural(len(qs), "question", "questions"), ""
		}
	case card.Name == toolBash && args["background"] == true: //nolint:revive // the argument may be absent or not a bool
		return "$ " + sum.target, "background"
	case card.Name == toolBash:
		return "$ " + sum.target, sum.detail
	default:
	}

	return sum.target, sum.detail
}

// mixBody is the card body, cut to the row limit until opened.
//
//nolint:funlen,cyclop,gocognit // one branch per case it draws
func (c *Chat) mixBody(id string, card fe.ToolCard, width int) []string {
	p := c.palette
	output := strings.TrimSpace(card.Output)

	if reason, denied := deniedReason(card); denied {
		if reason == "" {
			return []string{p.Fg(style.TextMuted, "Denied by you")}
		}

		return []string{p.Fg(style.TextMuted, "Denied · told the agent: ") + p.Fg(style.Text, reason)}
	}

	switch {
	case card.Name == toolTodo:
		return c.mixTodos(id, card)
	case card.Name == toolAsk && card.Status == fe.ToolDone:
		return c.mixAnswers(card, width)
	case card.Name == toolAsk:
		return nil // the dialog is open below; the card only names the question
	}

	if m := startedAgent.FindStringSubmatch(output); m != nil {
		return []string{p.Fg(style.TextMuted, "background") + p.Fg(style.TextSubtle, " · "+shortID(m[1]))}
	}

	if m := startedJob.FindStringSubmatch(output); m != nil { // the job's work page has the rest
		return []string{p.Fg(style.TextMuted, "job") + p.Fg(style.TextSubtle, " · "+shortID(m[1]))}
	}

	body := squeeze(toolBody(card))

	if card.Name == toolBash { // the header says "exit 2" or "cancelled" already, and the job's page has its log
		body = trimExitLine(trimCancelled(card, body))
	}

	if len(body) == 0 {
		return nil
	}

	full := c.expanded[id] || card.Expanded
	keep := limit(c.toolRows)

	if c.isCompact(card) {
		switch c.level(id, card) {
		case levelHeader:
			if card.Name != toolBash { // a command's output is the point of the call: it shows cut until opened
				return nil
			}

			keep = min(keep, previewRows) // a preview, as Claude Code keeps output short until opened
		case levelFull:
			full = true
		default:
		}
	}

	hidden := 0

	cut, tail := collapse, card.Name == toolBash // a command ends with its result or its error
	if tail {
		cut = collapseTail
	}

	if !full {
		body, hidden = cut(body, keep)
	}

	token := style.TextMuted
	if card.Status == fe.ToolError && card.Name != toolBash { // a command's output is its own; an error is ours to paint
		token = style.Danger
	}

	rows := make([]string, 0, len(body)+1)
	hint := p.Fg(style.TextSubtle, hiddenHint(hidden))

	if hidden > 0 && tail {
		rows = append(rows, hint)
	}

	for _, row := range body {
		for piece := range strings.SplitSeq(ansi.Wrap(row, max(1, width), ""), "\n") {
			rows = append(rows, p.Fg(token, piece))
		}
	}

	if hidden > 0 && !tail {
		rows = append(rows, hint)
	}

	return rows
}
