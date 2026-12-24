package chat

import (
	"cmp"
	"regexp"
	"strconv"
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

// mixTodos draws the written to-do list, cut to the row limit around the item in progress until opened.
func (c *Chat) mixTodos(id string, card fe.ToolCard) []string {
	todos, _ := card.Arguments["todos"].([]any)
	rows := make([]string, 0, len(todos))
	current := 0

	for i, raw := range todos {
		fields, _ := raw.(map[string]any)
		status := scalar(fields["status"])

		if status == todoInProgress {
			current = i
		}

		rows = append(rows, TodoRow(c.palette, status, scalar(fields["content"]), scalar(fields["activeForm"])))
	}

	keep := limit(c.toolRows)
	if len(rows) <= keep+1 || c.expanded[id] || card.Expanded {
		return rows
	}

	from := min(max(0, current-keep/2), len(rows)-keep)

	return append(rows[from:from+keep], c.palette.Fg(style.TextSubtle, hiddenHint(len(rows)-keep)))
}

// TodoRow is one to-do item as every screen draws it: its mark, then the text, or active for the one in progress.
func TodoRow(p style.Palette, status, text, active string) string {
	switch status {
	case todoCompleted, todoDone:
		return p.Fg(style.Success, icon.Done.Lead()) + style.Struck(p.Fg(style.TextSubtle, text))
	case todoInProgress:
		return p.Fg(style.Accent, icon.Running.Lead()) + p.Bold(style.Text, cmp.Or(active, text))
	default:
		return p.Fg(style.TextMuted, icon.Pending.Lead()) + p.Fg(style.Text, text)
	}
}

// mixAnswers is what the user picked for each question: the question muted, the answer under it in bold.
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

		rows = append(rows, p.Bold(style.Text, answer))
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

// mixWelcome is the empty chat, centered: the name, a sentence and the first keys, or how to get a model.
func (c *Chat) mixWelcome(width int) []string {
	p := c.palette
	sentence := "Ready when you are."
	steps := [][2]string{{"/", "commands"}, {"ctrl+p", "palette"}, {"?", "keys"}}

	if c.noModel {
		sentence, steps = "No model yet.", [][2]string{{"/provider login", "connects a provider"}}
	}

	keyCells, stepCells := 0, 0

	for _, step := range steps {
		keyCells = max(keyCells, len(step[0]))
	}

	for _, step := range steps {
		stepCells = max(stepCells, keyCells+len(stepGap)+len(step[1]))
	}

	center := func(text string, cells int) string {
		return ansi.Truncate(strings.Repeat(" ", max(0, width-cells)/2)+text, width, style.Ellipsis) //nolint:mnd // a half
	}

	const heading = 3 // the name, the sentence and a blank row

	out := make([]string, 0, heading+len(steps))
	out = append(out, center(p.Bold(style.Text, "piglin"), len("piglin")),
		center(p.Fg(style.TextMuted, sentence), len(sentence)), "")

	for _, step := range steps {
		key := p.Bold(style.Text, step[0]) + strings.Repeat(" ", keyCells-len(step[0])) + stepGap
		out = append(out, center(key+p.Fg(style.TextMuted, step[1]), stepCells))
	}

	return out
}

// stepGap parts a key of the welcome from what it does.
const stepGap = "  "

// trimExitLine drops "Command exited with code N" from the output.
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

// squeeze drops the blank rows around body and leaves one of each run of them inside.
func squeeze(body []string) []string {
	blank := func(row string) bool { return strings.TrimSpace(ansi.Strip(row)) == "" }
	out := make([]string, 0, len(body))

	for _, row := range body {
		if blank(row) && (len(out) == 0 || blank(out[len(out)-1])) {
			continue
		}

		out = append(out, row)
	}

	if len(out) > 0 && blank(out[len(out)-1]) {
		out = out[:len(out)-1]
	}

	return out
}

// trimCancelled drops what a cancelled command's result says after its output: that it was cancelled, and its log.
func trimCancelled(card fe.ToolCard, body []string) []string {
	if card.Status != fe.ToolCancelled {
		return body
	}

	for i, row := range body {
		if cancelledRow.MatchString(strings.TrimSpace(ansi.Strip(row))) {
			return squeeze(body[:i])
		}
	}

	return body
}

// cancelledRow starts what follows the output of a cancelled command.
var cancelledRow = regexp.MustCompile(`^(?:bash cancelled|Command aborted|Operation aborted|\[?Full output: )`)

// waits reports whether the card is the running call a permission prompt asks about, or a question itself.
func (c *Chat) waits(card fe.ToolCard) bool {
	return running(card) && !c.idle && (card.Name == toolAsk || c.waitingFor != "" && card.Name == c.waitingFor)
}

// deniedPrefix starts the result pig-durable' permission gate gives the model for a call the user denied.
const deniedPrefix = "The user denied this "

// deniedReason is what the user said when denying a call, "" for none.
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
