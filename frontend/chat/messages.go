package chat

import (
	"fmt"
	"strings"
	"time"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

const (
	messagePad = 2   // Crush's MessageLeftPaddingTotal
	maxText    = 120 // widest message text, for readability
)

// textWidth is the width messages wrap at inside a list of the given width.
func textWidth(width int) int {
	return max(1, min(width-messagePad, maxText))
}

func (c *Chat) markdown(width int, src string) []string {
	out, err := c.md.Render(c.theme, width, src)
	if err != nil {
		return strings.Split(ansi.Wrap(src, width, ""), "\n")
	}

	return strings.Split(out, "\n")
}

// userLines draws the message behind a primary `│` and one cell of padding.
func (c *Chat) userLines(text string, width int) []string {
	bar := c.palette.Fg(style.Primary, style.BorderThin) + " "

	return prefixed(c.markdown(textWidth(width), strings.TrimSpace(text)), bar)
}

func (c *Chat) assistantLines(text string, width int) []string {
	return prefixed(c.markdown(textWidth(width), text), strings.Repeat(" ", messagePad))
}

// thinkingLines draws the reasoning on a faint box, collapsed to its last lines unless expanded.
func (c *Chat) thinkingLines(id string, t fe.Thinking, width int) []string {
	inner := textWidth(width)

	if t.Hidden {
		return prefixed([]string{c.palette.Fg(style.FgMoreSubtle, "Thinking...")}, strings.Repeat(" ", messagePad))
	}

	lines := strings.Split(ansi.Wrap(strings.TrimSpace(t.Text), inner, ""), "\n")

	if !c.expanded[id] {
		kept, hidden := collapseTail(lines, limit(c.thinkingRows))
		if hidden > 0 {
			lines = append([]string{c.palette.Fg(style.FgMoreSubtle, hiddenHint(hidden)), ""}, kept...)
		}
	}

	for i, line := range lines {
		lines[i] = c.box(style.FgSubtle, line, inner)
	}

	return prefixed(lines, strings.Repeat(" ", messagePad))
}

// box fills a row to width on the faint background, in the foreground token.
func (c *Chat) box(foreground style.Token, line string, width int) string {
	painted := c.palette.Fg(foreground, line)
	filler := strings.Repeat(" ", max(0, width-ansi.StringWidth(line)))

	return c.palette.Bg(style.BgLeastVisible, painted+filler)
}

func (c *Chat) thoughtFooter(d time.Duration) []string {
	title := c.palette.Fg(style.FgSubtle, "Thought for ")

	return prefixed([]string{"", title + c.palette.Fg(style.FgSubtle, formatDuration(d))}, strings.Repeat(" ", messagePad))
}

func (c *Chat) errorLines(lines []string, width int) []string {
	var out []string

	for _, line := range lines {
		for row := range strings.SplitSeq(ansi.Wrap(line, textWidth(width), ""), "\n") {
			out = append(out, c.palette.Fg(style.Error, row))
		}
	}

	return prefixed(out, strings.Repeat(" ", messagePad))
}

// turnFooter is `◇ model via provider in <dur> ───`, drawn after the last assistant message of a prompt.
func (c *Chat) turnFooter(usage *fe.TurnUsage, width int) []string {
	if usage == nil || c.footer.Model == "" {
		return nil
	}

	text := c.palette.Fg(style.FgSubtle, style.ModelIcon) + " " + c.palette.Fg(style.FgMoreSubtle, c.footer.Model)

	if c.footer.Provider != "" {
		text += " " + c.palette.Fg(style.FgSubtle, "via "+c.footer.Provider)
	}

	text += " " + c.palette.Fg(style.FgSubtle, "in "+formatDuration(usage.Duration)) + " "

	fill := max(0, textWidth(width)-ansi.StringWidth(ansi.Strip(text)))

	line := strings.Repeat(" ", messagePad) + text
	line += c.palette.Fg(style.Separator, strings.Repeat(style.SectionSeparator, fill))

	return []string{line}
}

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

func prefixed(lines []string, prefix string) []string {
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = prefix + line
	}

	return out
}

// noticeLines draws PiG's own lines, except a skill invocation whose source reaches us: that is Markdown, collapsed
// like a tool body.
func (c *Chat) noticeLines(n fe.Lines, width int) []string {
	name, content, ok := dialog.SkillSource(n)
	if !ok {
		return n.Lines
	}

	lines := dialog.SkillLines(c.palette, &c.md, c.theme, width, name, content)
	if n.View.Root.Expanded {
		return lines
	}

	kept, hidden := collapse(lines, limit(c.toolRows))
	if hidden > 0 {
		kept = append(kept, "  "+c.palette.Fg(style.FgMostSubtle, hiddenHint(hidden)))
	}

	return kept
}
