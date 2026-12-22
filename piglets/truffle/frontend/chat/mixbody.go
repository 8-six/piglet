package chat

import (
	"cmp"
	"strconv"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/style"
)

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

// mixWelcome is the empty chat, drawn on top of the composer: the name, then what to type. The folder,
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

// deniedPrefix starts the result pig-durable' permission gate gives the model for a call the user denied.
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
