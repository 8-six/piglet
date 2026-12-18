package chat

// Tool cards in the mixed look (TRUFFLE_STYLE=mix): the header and a body processed for each tool instead of its raw
// text, framed in the design of mixcard.go. A prototype, not part of the shipped frontend.

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/style"
)

// mixPad is the cells before a card's text, lined up with the text of a message.
const mixPad = 2

var (
	startedAgent = regexp.MustCompile(`^Started subagent (\S+) \(([^)]+)\)`)
	startedJob   = regexp.MustCompile(`^Started background job (\S+?)\.? Log: (\S+)`)
)

// mixTool draws a tool card in the design TRUFFLE_CARDS picks: the header, then the processed body lined up under the
// header's text. An edit's diff keeps its own coloured rows.
func (c *Chat) mixTool(id string, card fe.ToolCard, width int) []string {
	fg := c.fgFor(id)
	f := cardFrame{p: c.palette, design: style.Cards, state: c.mixState(card), width: width}
	inner := f.inner()

	var out []string
	if f.design == style.CardsPi { // Pi pads a tool's box above and below
		out = append(out, f.blank())
	}

	out = append(out, f.row(c.mixHeader(card, inner, fg, f.state)))

	diff := c.mixDiff(id, card, inner, fg)
	body := c.mixBody(id, card, inner, fg)

	if f.design == style.CardsZen && (diff != nil || len(body) > 0) {
		out = append(out, f.blank())
	}

	for _, row := range diff {
		if f.design == style.CardsZen {
			out = append(out, f.own(row.paint(c.palette, f.design, f.bg(), inner)))
		} else {
			out = append(out, f.row(row.paint(c.palette, f.design, f.bg(), inner)))
		}
	}

	if diff == nil {
		for _, row := range body {
			out = append(out, f.row(row))
		}
	}

	if f.design == style.CardsPi {
		out = append(out, f.blank())
	}

	return out
}

// previewRows is how many rows of a command's output or a file a closed card shows.
const previewRows = 5

// pathTools name a file or folder after their name, which the header paints as a link.
var pathTools = map[string]bool{ //nolint:gochecknoglobals // a set
	toolRead: true, toolEdit: true, toolWrite: true, "ls": true,
}

// mixHeader is "edit  frontend/chat/chat.go +4 -1  running": the tool's name in lower case, what it acted on, the size
// of its change, the muted detail and, in words, how it went when it did not simply work.
func (c *Chat) mixHeader(card fe.ToolCard, width int, fg painter, state cardState) string {
	p := c.palette
	target, detail := mixTarget(card)
	word, wordToken := c.stateWord(card, state)

	head := p.Bold(style.ToolTitle, strings.ToLower(toolTitle(card.Name))) + "  "

	tail := c.diffTail(summarize(card), fg)

	switch {
	case state == stateDenied:
	case state == stateFailed && (strings.HasPrefix(detail, "exit ") || strings.HasPrefix(detail, "failed")):
		tail += "  " + fg(style.Error, detail)
		word = ""
	case detail != "":
		tail += "  " + fg(style.TextMuted, detail)
	default:
	}

	if word != "" {
		tail += "  " + p.Fg(wordToken, word)
	}

	room := max(0, width-ansi.StringWidth(head)-ansi.StringWidth(tail))
	target = ansi.Truncate(target, room, style.Ellipsis)

	switch {
	case strings.HasPrefix(target, "$ "):
		target = fg(style.TextMuted, "$ ") + fg(style.Text, strings.TrimPrefix(target, "$ "))
	case pathTools[card.Name]:
		target = fg(style.MdLink, target)
	default:
		target = fg(style.Text, target)
	}

	return head + target + tail
}

// mixTarget is what the header names after the tool, painted, and the muted detail at its end.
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
	case card.Name == toolAsk && (card.Status == fe.ToolPending || card.Status == fe.ToolRunning):
		return "waiting for your answer", ""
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

// mixBody is the card's body for the tool: a to-do list, the answer to a question, a subagent or background job that
// started, or the output, cut to the row limit until the card is opened.
//
//nolint:funlen,cyclop,gocognit // one branch per case it draws
func (c *Chat) mixBody(id string, card fe.ToolCard, width int, fg painter) []string {
	p := c.palette
	output := strings.TrimSpace(ansi.Strip(card.Output))

	if reason, denied := deniedReason(card); denied {
		if reason == "" {
			return []string{p.Fg(style.TextMuted, "Denied by you")}
		}

		return []string{p.Fg(style.TextMuted, "Denied · told the agent: ") + p.Fg(style.FgBase, reason)}
	}

	switch {
	case card.Name == toolTodo:
		return c.mixTodos(card)
	case card.Name == toolAsk && card.Status == fe.ToolDone:
		return c.mixAnswers(card, width)
	case card.Name == toolAsk:
		return nil // the dialog is open below; the card only names the question
	}

	if m := startedAgent.FindStringSubmatch(output); m != nil {
		return []string{p.Fg(style.TextMuted, "background") + p.Fg(style.FgMoreSubtle, " · "+shortID(m[1]))}
	}

	if m := startedJob.FindStringSubmatch(output); m != nil { // the job's work page has the rest
		return []string{p.Fg(style.TextMuted, "background") + p.Fg(style.FgMoreSubtle, " · "+shortID(m[1]))}
	}

	body := toolBody(card)
	if card.Name == toolBash { // the header says "exit 2" already
		body = trimExitLine(body)
	}

	if len(body) == 0 {
		return nil
	}

	full := c.expanded[id] || card.Expanded
	if c.isCompact(card) {
		switch c.level(id, card) {
		case levelHeader:
			if card.Name != toolBash { // a command's output is the point of the call: it shows cut until opened
				return nil
			}
		case levelFull:
			full = true
		default:
		}
	}

	hidden := 0

	if !full {
		rows := limit(c.toolRows)
		if card.Name == toolBash || card.Name == toolRead { // a preview: Claude Code keeps output short until opened
			rows = min(rows, previewRows)
		}

		body, hidden = collapse(body, rows)
		body = slices.Clone(body)
	}

	rows := make([]string, 0, len(body)+1)

	for _, row := range body {
		for piece := range strings.SplitSeq(ansi.Wrap(row, max(1, width), ""), "\n") {
			rows = append(rows, fg(style.ToolOutput, piece))
		}
	}

	if hidden > 0 {
		rows = append(rows, fg(style.TextSubtle, hiddenHint(hidden)))
	}

	return rows
}

// mixTodos is the to-do list the call wrote, one row each behind a Markdown task box: done ones struck and muted,
// the one in progress in its active form behind "[~]".
func (c *Chat) mixTodos(card fe.ToolCard) []string {
	p := c.palette
	todos, _ := card.Arguments["todos"].([]any)
	rows := make([]string, 0, len(todos))

	for _, raw := range todos {
		fields, _ := raw.(map[string]any)
		text := scalar(fields["content"])

		switch scalar(fields["status"]) {
		case todoCompleted:
			rows = append(rows, p.Fg(style.TextSubtle, "[x] ")+style.Struck(p.Fg(style.TextSubtle, text)))
		case "in_progress":
			rows = append(rows, p.Fg(style.Accent, "[~] ")+p.Bold(style.Text, cmp.Or(scalar(fields["activeForm"]), text)))
		default:
			rows = append(rows, p.Fg(style.MdListBullet, "[ ] ")+p.Fg(style.Text, text))
		}
	}

	return rows
}

// mixAnswers is what the user picked for each question: the question muted, the answer under it in the accent.
func (c *Chat) mixAnswers(card fe.ToolCard, width int) []string {
	p := c.palette
	output := strings.TrimSpace(ansi.Strip(card.Output))

	if strings.HasPrefix(output, askDismissed) {
		return []string{p.Fg(style.TextMuted, "dismissed without an answer")}
	}

	qs, _ := card.Arguments["questions"].([]any)
	single := len(qs) == 1 // the header already names the one question

	var rows []string

	for line := range strings.SplitSeq(output, "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "-"))
		if line == "" || strings.HasPrefix(line, "The user answered") {
			continue
		}

		question, answer, found := cutAnswer(line)
		if !found {
			rows = append(rows, p.Fg(style.Text, line))

			continue
		}

		if !single {
			rows = append(rows, p.Fg(style.TextMuted, ansi.Truncate(question, width, style.Ellipsis)))
		}

		rows = append(rows, p.Bold(style.Accent, answer))
	}

	return rows
}

// cutAnswer splits `"Which fix?": Refresh on activity`, the line the ask tool writes for each answer.
func cutAnswer(line string) (question, answer string, ok bool) {
	quoted, err := strconv.QuotedPrefix(line)
	if err != nil {
		return "", "", false
	}

	question, err = strconv.Unquote(quoted)
	if err != nil {
		return "", "", false
	}

	return question, strings.TrimSpace(strings.TrimPrefix(line[len(quoted):], ":")), true
}

// shortID is the start of a long id, "general-TJYO…-2" or "7e5ac74c", enough to tell runs apart.
func shortID(id string) string {
	const keep = 8

	if mode, rest, found := strings.Cut(id, "-"); found && len(rest) > keep {
		if i := strings.LastIndex(rest, "-"); i > keep {
			return mode + "-" + rest[:4] + style.Ellipsis + rest[i:]
		}
	}

	if len(id) > keep*2 && !strings.Contains(id, "-") {
		return id[:keep]
	}

	return id
}

// mixWelcome is the mixed look's empty chat, drawn on top of the composer: the name, then what to type. The folder,
// the model and the context are on the box already, so the welcome does not repeat them.
func (c *Chat) mixWelcome(width int) []string {
	p := c.palette
	pad := strings.Repeat(" ", messagePad)
	room := max(1, width-messagePad)
	dot := p.Fg(style.FgMoreSubtle, " · ")
	key := func(k, desc string) string { return p.Fg(style.Text, k) + " " + p.Fg(style.TextMuted, desc) }

	keysRow := key("/", "commands") + dot + key("ctrl+p", "palette") + dot + key("?", "keys")

	return []string{
		pad + p.Bold(style.Primary, "Truffle") + p.Fg(style.TextMuted, "  ready when you are"),
		pad + ansi.Truncate(keysRow, room, style.Ellipsis),
	}
}

// trimExitLine drops PiG's "Command exited with code N" line from the end of a command's output, with the blank rows
// before it.
func trimExitLine(body []string) []string {
	end := len(body)
	for end > 0 && strings.TrimSpace(ansi.Strip(body[end-1])) == "" {
		end--
	}

	if end == 0 || exitCode(ansi.Strip(body[end-1])) == "" {
		return body
	}

	end--
	for end > 0 && strings.TrimSpace(ansi.Strip(body[end-1])) == "" {
		end--
	}

	return body[:end]
}

// waits reports whether the card is the running call a permission prompt asks about.
func (c *Chat) waits(card fe.ToolCard) bool {
	return c.waitingFor != "" && card.Name == c.waitingFor && running(card)
}

// deniedPrefix starts the result pig-agents' permission gate gives the model for a call the user denied.
const deniedPrefix = "The user denied this "

// deniedReason reads a call the user denied at the permission prompt: what they told the agent to do instead, "" when
// they gave no reason. The model's own wording, "Ask them how to proceed", is for the model, not the user.
func deniedReason(card fe.ToolCard) (reason string, denied bool) {
	if card.Status != fe.ToolError {
		return "", false
	}

	output := strings.TrimSpace(ansi.Strip(card.Output))

	rest, ok := strings.CutPrefix(output, deniedPrefix+card.Name+" call")
	if !ok {
		return "", false
	}

	if reason, given := strings.CutPrefix(rest, ": "); given {
		return strings.TrimSpace(reason), true
	}

	return "", true
}
