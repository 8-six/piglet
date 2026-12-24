package chat

import (
	"cmp"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/states"
	"github.com/8-six/piglin/frontend/style"
)

var (
	// cancelled is what PiG writes for a turn the user stopped.
	cancelled = regexp.MustCompile(`^(?:Operation aborted|Aborted after \d+ retry attempts?)$`)
	// apiMessage is the message in the JSON body of a provider's error.
	apiMessage = regexp.MustCompile(`"message"\s*:\s*("(?:\\.|[^"\\])*")`)
	// apiStatus is the HTTP status an error starts with.
	apiStatus = regexp.MustCompile(`^(\d{3})\b`)
)

// gaveUp starts PiG's notice after the last retry, which repeats the error above it.
const gaveUp = "Retry failed after "

// turnErrorLines says why a turn ended early: a muted line when the user stopped it, else the error, the attempt it was
// and what to do.
func (c *Chat) turnErrorLines(lines []string, attempts, width int) []string {
	text := states.CleanError(ansi.Strip(strings.Join(lines, " ")))
	if text == "" {
		return nil
	}

	p := c.palette
	if cancelled.MatchString(text) {
		return []string{strings.Repeat(" ", mixPad) + p.Fg(style.TextMuted, "Cancelled")}
	}

	f := cardFrame{p: p, state: stateFailed, width: width}

	head := p.Bold(style.Danger, "Error")
	if attempts > 1 {
		head += "  " + p.Fg(style.TextMuted, "attempt "+strconv.Itoa(attempts))
	}

	out := []string{f.head(head)}
	add := func(token style.Token, text string) {
		for row := range strings.SplitSeq(ansi.Wrap(text, f.text(), ""), "\n") {
			out = append(out, f.row(p.Fg(token, row)))
		}
	}

	message, next := readError(text)
	add(style.Text, message)

	if c.idle { // while PiG tries again there is nothing to do
		add(style.TextMuted, next)
	}

	return out
}

// errorLines is the notice of something that failed outside a turn, drawn as the error of a turn.
func (c *Chat) errorLines(message string, width int) []string {
	f := cardFrame{p: c.palette, state: stateFailed, width: width}
	out := []string{f.head(c.palette.Bold(style.Danger, "Error"))}
	text := cmp.Or(states.CleanError(message), "Something went wrong.")

	for row := range strings.SplitSeq(ansi.Wrap(text, f.text(), ""), "\n") {
		out = append(out, f.row(c.palette.Fg(style.Text, row)))
	}

	return out
}

// readError is the message of a provider's error without its JSON, and what the user can do about it.
func readError(text string) (message, next string) {
	message = text
	status := apiStatus.FindString(text)

	if m := apiMessage.FindStringSubmatch(text); m != nil {
		var inner string
		if json.Unmarshal([]byte(m[1]), &inner) == nil && inner != "" {
			message = inner
		}

		if status != "" {
			message += " (" + status + ")"
		}
	}

	switch status {
	case "401", "403":
		return message, "/provider login connects the provider again"
	case "413":
		return message, "/compact makes the conversation shorter"
	default:
		return message, "Send a message to try again, or /model to switch"
	}
}

// failed reports whether the entry is a turn that ended in an error the user did not cause.
func failed(e entry) bool {
	turn, ok := e.node.(fe.AssistantTurn)

	return ok && len(turn.TerminalError) > 0 &&
		!cancelled.MatchString(ansi.Strip(strings.Join(turn.TerminalError, " ")))
}

// triedAgain reports whether the entry at i is an error that the error of a later attempt, or PiG's last word on the
// retries, repeats. It counts the attempts of the one that shows.
func (c *Chat) triedAgain(i int) bool {
	e := c.entries[i]
	if n, ok := e.node.(fe.Toast); ok && n.Source == HostSource {
		return strings.HasPrefix(states.CleanError(n.Text), gaveUp) && c.neighbour(i, -1) >= 0
	}

	if !failed(e) {
		return false
	}

	if turn, _ := e.node.(fe.AssistantTurn); len(turn.Parts) == 0 && c.neighbour(i, 1) >= 0 {
		return true
	}

	n := 1
	for j := c.neighbour(i, -1); j >= 0; j = c.neighbour(j, -1) {
		n++
	}

	if n > 1 && c.attempts[e.id] != n {
		if c.attempts == nil {
			c.attempts = map[string]int{}
		}

		c.attempts[e.id] = n
		c.entries[i].lines = nil
	}

	return false
}

// neighbour is the failed turn next to entry i in the direction step, -1 when something else comes first.
func (c *Chat) neighbour(i, step int) int {
	for j := i + step; j >= 0 && j < len(c.entries); j += step {
		if failed(c.entries[j]) {
			return j
		}

		switch c.entries[j].node.(type) {
		case fe.AssistantTurn, fe.MarkdownText, fe.ToolCard:
			return -1
		default: // a notice between the attempts
		}
	}

	return -1
}
