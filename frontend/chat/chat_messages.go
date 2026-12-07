package chat

import (
	"strings"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/skills"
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

// drawText draws a message on its own, outside a turn: an assistant message always takes its header.
func (c *Chat) drawText(text fe.MarkdownText, width int) []string {
	return c.turnText(text, width, c.assistantHeader())
}

func (c *Chat) markdown(width int, src string) []string {
	out, err := c.md.Render(c.theme, width, src)
	if err != nil {
		return strings.Split(ansi.Wrap(src, width, ""), "\n")
	}

	return strings.Split(out, "\n")
}

// userLines draws the message as a block: a `│ User` header, then the text behind the same primary `│`.
func (c *Chat) userLines(text string, width int) []string {
	bar := c.palette.Fg(style.Primary, style.BorderThin)
	header := bar + " " + c.palette.Bold(style.Primary, labelUser)

	body := c.markdown(textWidth(width)-messagePad, strings.TrimSpace(c.chipText(text)))

	return block(header, c.chipLines(body), bar+" ")
}

// assistantHeader is the `◇ Assistant` header row of an assistant block.
func (c *Chat) assistantHeader() string {
	icon := c.palette.Fg(style.FgSubtle, style.ModelIcon)

	return strings.Repeat(" ", messagePad) + blockHeader(icon, labelAssistant, style.FgSubtle, c.palette.Fg)
}

// assistantBody is the text of an assistant block, under the label of its header.
func (c *Chat) assistantBody(text string, width int) []string {
	indent := strings.Repeat(" ", messagePad+messagePad) // the header's pad, then its icon

	return prefixed(c.markdown(textWidth(width)-messagePad, text), indent)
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

// noticeLines draws PiG's own lines, except a skill invocation whose source reaches us: that is Markdown, collapsed
// like a tool body.
func (c *Chat) noticeLines(n fe.Lines, width int) []string {
	name, content, ok := skills.Source(n)
	if !ok {
		return n.Lines
	}

	lines := skills.Lines(c.palette, &c.md, c.theme, width, name, content)
	if n.View.Root.Expanded {
		return lines
	}

	kept, hidden := collapse(lines, limit(c.toolRows))
	if hidden > 0 {
		kept = append(kept, "  "+c.palette.Fg(style.FgMostSubtle, hiddenHint(hidden)))
	}

	return kept
}

func prefixed(lines []string, prefix string) []string {
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = prefix + line
	}

	return out
}
