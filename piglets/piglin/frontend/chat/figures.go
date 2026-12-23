package chat

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/8-six/piglin/extensions/pig-kit/termtext"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/format"
	"github.com/8-six/piglin/frontend/style"
)

// tokenUsage writes "1020/200000" as "1k/200k", and anything else as it is.
func tokenUsage(value string) string {
	used, limit, ok := usage(value, "")
	if !ok {
		return value
	}

	return format.Tokens(used) + "/" + format.Tokens(limit)
}

func scalar(value any) string {
	if value == nil {
		return ""
	}

	text := termtext.Plain(fmt.Sprint(value))

	return strings.Join(strings.Fields(text), " ")
}

// scalarRaw is a string argument as it is, with its line breaks.
func scalarRaw(value any) string {
	text, _ := value.(string)

	return termtext.Plain(text)
}

func number(value any) (int, bool) {
	n, ok := value.(float64)

	return int(n), ok
}

func firstOf(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}

	return ""
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}

	return strconv.Itoa(n) + " " + many
}

// countLines counts the lines of text, blank ones included; a final line break does not start another line.
func countLines(text string) int {
	if text == "" {
		return 0
	}

	return strings.Count(strings.TrimSuffix(text, "\n"), "\n") + 1
}

func (c *Chat) turnLines(id string, turn fe.AssistantTurn, width int) []string {
	var out []string

	add := func(rows []string) {
		if len(rows) == 0 {
			return
		}

		if len(out) > 0 {
			out = append(out, "")
		}

		out = append(out, rows...)
	}

	header := c.assistantHeader() // the first text of the turn carries it

	var duration time.Duration
	if turn.TurnUsage != nil {
		duration = turn.TurnUsage.Duration
	}

	for _, part := range turn.Parts {
		if part.Thinking != nil {
			add(c.thinkingLines(id, *part.Thinking, width, duration))
		}

		if part.Markdown != nil {
			text := c.turnText(*part.Markdown, width, header)
			if len(text) > 0 {
				header = ""
			}

			add(text)
		}
	}

	add(c.turnErrorLines(turn.TerminalError, c.attempts[id], width))

	return out
}

// turnText draws one text part of a turn; header, when set, is the block header to put above the first one.
func (c *Chat) turnText(text fe.MarkdownText, width int, header string) []string {
	if strings.TrimSpace(text.Text) == "" {
		return nil
	}

	if text.Role == fe.RoleUser {
		return c.userLines(text.Text, width)
	}

	body := c.assistantBody(text.Text, width) // already behind the assistant bar
	if header == "" {
		return body
	}

	return append([]string{header}, body...)
}

// turnFooter is "provider/model · in 2s · 41 tok/s · 3.1k in · 120 out · cache 80%".
// It is kept in e, whose lines have just been drawn or are still good, as every frame shows the footers of all turns.
func (c *Chat) turnFooter(e *entry, turn fe.AssistantTurn, width int) []string {
	if turn.TurnUsage == nil {
		return nil
	}

	model := c.modelOf(e.id, turn.MessageID)
	if e.footer == nil || e.footerModel != model {
		e.footer, e.footerModel = c.mixTurnFooter(model, turn.TurnUsage, width), model
	}

	return e.footer
}

// minSpeedTime is the shortest turn whose output speed means anything.
const minSpeedTime = 200 * time.Millisecond

// turnFigures are the time, speed, tokens and cache share.
func turnFigures(u *fe.TurnUsage) []string {
	parts := []string{"in " + format.Duration(u.Duration)}

	if u.Output > 0 && u.Duration >= minSpeedTime {
		parts = append(parts, format.Speed(float64(u.Output)/u.Duration.Seconds()))
	}

	if u.Input > 0 {
		parts = append(parts, style.Compact(u.Input)+" in")
	}

	if u.Output > 0 {
		parts = append(parts, style.Compact(u.Output)+" out")
	}

	if prompt := u.CacheRead + u.Input; prompt > 0 {
		parts = append(parts, "cache "+format.Percent(float64(u.CacheRead)*percentOf/float64(prompt)))
	}

	return parts
}

const percentOf = 100

// running reports whether the call has not finished yet.
func running(card fe.ToolCard) bool {
	return card.Status == fe.ToolPending || card.Status == fe.ToolRunning
}
