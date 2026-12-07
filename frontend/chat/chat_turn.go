package chat

import (
	"fmt"
	"math"
	"strings"
	"time"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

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

	thought := false
	header := c.assistantHeader() // the first text of the turn carries it

	for _, part := range turn.Parts {
		if part.Thinking != nil {
			add(c.thinkingLines(id, *part.Thinking, width))

			thought = thought || finishedThought(part.Thinking)
		}

		if part.Markdown != nil {
			text := c.turnText(*part.Markdown, width, header)
			if len(text) > 0 {
				header = ""
			}

			add(text)
		}
	}

	if thought && turn.TurnUsage != nil && turn.TurnUsage.Duration > 0 {
		add(c.thoughtFooter(turn.TurnUsage.Duration))
	}

	add(c.errorLines(turn.TerminalError, width))

	return out
}

// finishedThought reports whether the reasoning is whole and shows, so the turn ends with its duration.
func finishedThought(t *fe.Thinking) bool {
	return !t.Streaming && !t.Hidden && readableThinking(t.Text) != ""
}

// turnText draws one text part of a turn; header, when set, is the block header to put above the first one.
func (c *Chat) turnText(text fe.MarkdownText, width int, header string) []string {
	if strings.TrimSpace(text.Text) == "" {
		return nil
	}

	if text.Role == fe.RoleUser {
		return c.userLines(text.Text, width)
	}

	body := c.assistantBody(text.Text, width)
	if header == "" {
		return body
	}

	return block(header, body, "")
}

// turnFooter is `◇ model via provider in <dur> · <tok/s> · in <n> · out <n> · cache <pct>`, drawn after the last
// assistant message of a prompt; only the figures the turn has show.
func (c *Chat) turnFooter(usage *fe.TurnUsage, width int) []string {
	if usage == nil || c.footer.Model == "" {
		return nil
	}

	text := c.palette.Fg(style.FgSubtle, style.ModelIcon) + " " + c.palette.Fg(style.FgMoreSubtle, c.footer.Model)

	if c.footer.Provider != "" {
		text += " " + c.palette.Fg(style.FgSubtle, "via "+c.footer.Provider)
	}

	text += " " + c.palette.Fg(style.FgSubtle, strings.Join(turnFigures(usage), " "+style.DetailSeparator+" "))

	return []string{ansi.Truncate(strings.Repeat(" ", messagePad)+text, width, style.Ellipsis)}
}

// minSpeedTime is the shortest turn whose output speed means anything.
const minSpeedTime = 200 * time.Millisecond

// turnFigures are the footer's parts after the model: the time, the output speed, the tokens in and out, and the share
// of the prompt the cache served.
func turnFigures(u *fe.TurnUsage) []string {
	parts := []string{"in " + formatDuration(u.Duration)}

	if u.Output > 0 && u.Duration >= minSpeedTime {
		parts = append(parts, fmt.Sprintf("%.1f tok/s", float64(u.Output)/u.Duration.Seconds()))
	}

	if u.Input > 0 {
		parts = append(parts, "in "+style.Compact(u.Input))
	}

	if u.Output > 0 {
		parts = append(parts, "out "+style.Compact(u.Output))
	}

	if prompt := u.CacheRead + u.Input; prompt > 0 {
		parts = append(parts, fmt.Sprintf("cache %d%%", int(math.Round(float64(u.CacheRead)*percentOf/float64(prompt)))))
	}

	return parts
}

const percentOf = 100

// formatDuration is Crush's elapsed-time format: `3s`, `1m 5s`, `2h 3m`.
func formatDuration(d time.Duration) string {
	minutes := int(d % time.Hour / time.Minute)
	seconds := int(d % time.Minute / time.Second)

	switch {
	case d >= time.Hour:
		return fmt.Sprintf("%dh %dm", int(d/time.Hour), minutes)
	case d >= time.Minute:
		return fmt.Sprintf("%dm %ds", minutes, seconds)
	default:
		return fmt.Sprintf("%ds", seconds)
	}
}
