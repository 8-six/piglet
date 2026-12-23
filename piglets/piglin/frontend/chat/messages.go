package chat

import (
	"regexp"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/states"
	"github.com/8-six/piglin/frontend/style"
	"github.com/8-six/piglin/frontend/truncate"
)

// extensionErrorPrefix is the start of PiG's themed notice for an extension handler error.
var extensionErrorPrefix = regexp.MustCompile(`^Extension "[^"]+" error: (.+)$`)

// drawText draws a message on its own, outside a turn: an assistant message always takes its header.
func (c *Chat) drawText(text fe.MarkdownText, width int) []string {
	return c.turnText(text, width, c.assistantHeader())
}

// extensionErrorMessage joins PiG's wrapped extension error notice lines and returns the message without its prefix.
func extensionErrorMessage(lines []string) (string, bool) {
	parts := make([]string, 0, len(lines))

	for _, line := range lines {
		if text := strings.TrimSpace(ansi.Strip(line)); text != "" {
			parts = append(parts, text)
		}
	}

	match := extensionErrorPrefix.FindStringSubmatch(strings.Join(parts, " "))
	if match == nil {
		return "", false
	}

	return match[1], true
}

// shortenErrorPath middle-truncates a leading path in an error message so path and detail fit in width cells.
func shortenErrorPath(message string, width int) string {
	path, rest, ok := strings.Cut(message, ": ")
	if !ok || !strings.ContainsAny(path, `/\`) {
		return message
	}

	room := max(minErrorPath, width-ansi.StringWidth(rest)-errorPathGap)

	return truncate.Path(path, room) + ": " + rest
}

func prefixed(lines []string, prefix string) []string {
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = prefix + line
	}

	return out
}

func (c *Chat) markdown(width int, src string) []string {
	out, err := c.md.Render(c.theme, width, src)
	if err != nil {
		return strings.Split(ansi.Wrap(src, width, ""), "\n")
	}

	return strings.Split(out, "\n")
}

// userLines draws the user's message: behind an accent "›", with no background.
func (c *Chat) userLines(text string, width int) []string {
	goal, ok := parseGoalPrompt(text)
	if ok {
		return c.mixGoal(goal, width)
	}

	return c.mixUser(text, width)
}

const (
	statusRunning = "running"
	statusFailed  = "failed"
	// statusInterrupted is a call with no result while nothing runs: a restart or a crash cut it off.
	statusInterrupted = "interrupted"
	welcomeCwdMin     = 8
	welcomeCwdMax     = 32
	errorPad          = 2
	minErrorPath      = 12
	errorPathGap      = 2
)

// assistantHeader is the `│ Assistant` header row of an assistant block.
func (c *Chat) assistantHeader() string {
	return ""
}

func isNotice(node fe.Node) bool {
	switch node.(type) {
	case fe.Lines, fe.Toast:
		return true
	default:
		return false
	}
}

// assistantBody is the text of an assistant block, under the label of its header.
func (c *Chat) assistantBody(text string, width int) []string {
	return c.mixAssistant(text, width)
}

// noticeLines draws PiG's notices: errors, skill sources or plain lines.
func (c *Chat) noticeLines(n fe.Lines, width int) []string {
	if message, ok := extensionErrorMessage(n.Lines); ok {
		inner := max(1, textWidth(width))

		return states.Error(c.palette, "Error", shortenErrorPath(message, max(1, inner-errorPad)), inner)
	}

	run, isShell := parseShellRun(n.Lines)
	if isShell {
		return c.mixShell(run, width)
	}

	if name, body, ok := skillBlock(n); ok {
		return c.skillCard(name, body, width)
	}

	return onColumn(trimNotice(n.Lines))
}

// trimNotice drops the blank rows and the rules around PiG's own notices: every block has one blank row above it.
func trimNotice(lines []string) []string {
	edge := func(line string) bool {
		return strings.Trim(ansi.Strip(line), " "+style.SectionSeparator) == ""
	}

	for len(lines) > 0 && edge(lines[0]) {
		lines = lines[1:]
	}

	for len(lines) > 0 && edge(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}

	return lines
}

// onColumn moves a notice that PiG drew one cell from the edge to the column of all text.
func onColumn(lines []string) []string {
	const drawn = mixPad - 1

	for _, line := range lines {
		text := ansi.Strip(line)
		if strings.TrimSpace(text) != "" && len(text)-len(strings.TrimLeft(text, " ")) < drawn {
			return lines
		}
	}

	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = " " + strings.TrimSuffix(line, " ")
	}

	return out
}

// welcome is the empty-chat block: PiG, the short working directory and the first keys.
func (c *Chat) welcome(width int) []string {
	return c.mixWelcome(width)
}

// goalStatusRows lays out the /goal status notice as S13 key/value rows wrapped in width cells.
func goalStatusRows(palette style.Palette, text string, width int) ([]string, bool) {
	const keyWidth = 11 // "Stop reason"

	lines := strings.Split(text, "\n")

	labels := [...]string{"Goal", "Status", "Turns", "Tokens", "Stop reason"}
	if len(lines) < 4 || len(lines) > len(labels) {
		return nil, false
	}

	keys := make([]string, len(lines))
	values := make([]string, len(lines))

	for i, line := range lines {
		key, value, ok := strings.Cut(line, ": ")
		if !ok || key != labels[i] {
			return nil, false
		}

		keys[i], values[i] = key, goalValue(key, value)
	}

	valueWidth := max(1, width-keyWidth-1)
	rows := make([]string, 0, len(lines))

	for i := range keys {
		for j, line := range strings.Split(ansi.Wrap(values[i], valueWidth, ""), "\n") {
			if j == 0 {
				rows = append(rows, dialog.KeyValue(palette, keys[i], line, keyWidth))

				continue
			}

			rows = append(rows, strings.Repeat(" ", keyWidth+1)+palette.Fg(style.Text, line))
		}
	}

	return rows, true
}

// goalValue is a value of the goal's status in the words and figures of the other screens.
func goalValue(key, value string) string {
	switch {
	case key == "Tokens":
		return tokenUsage(value)
	case value == "aborted":
		return wordCancelled
	default:
		return value
	}
}
