package chat

import (
	"regexp"
	"strings"
	"time"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

// thinkingLines draws the reasoning on a faint box, collapsed to its last lines unless expanded.
func (c *Chat) thinkingLines(id string, t fe.Thinking, width int) []string {
	inner := textWidth(width)

	if t.Hidden {
		return prefixed([]string{c.palette.Fg(style.FgMoreSubtle, "Thinking...")}, strings.Repeat(" ", messagePad))
	}

	text := readableThinking(t.Text)
	if text == "" {
		if !t.Streaming {
			return nil
		}

		return prefixed([]string{c.palette.Fg(style.FgMoreSubtle, "Thinking...")}, strings.Repeat(" ", messagePad))
	}

	lines := c.plainMarkdown(inner, text)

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

// readableThinking is the reasoning a person can read: the text without the encrypted reasoning tokens some providers
// stream in the same field (SubQ sends "rt1.0.<base64>" in delta.reasoning). The token stays in the stored block, since
// PiG sends it back to the provider on the next turn; only the chat leaves it out.
func readableThinking(text string) string {
	return strings.TrimSpace(opaqueReasoning.ReplaceAllString(text, ""))
}

// opaqueReasoning matches an encrypted reasoning token: "rt", a version, and its base64 body.
var opaqueReasoning = regexp.MustCompile(`rt\d+\.\d+\.[A-Za-z0-9+/=]+`)

// plainMarkdown is src laid out as Markdown (lists, quotes, code blocks, no emphasis marks) without colours, so the box
// paints it in one muted tone as Crush's plain renderer does for reasoning.
func (c *Chat) plainMarkdown(width int, src string) []string {
	out, err := c.md.RenderPlain(width, src)
	if err != nil {
		return strings.Split(ansi.Wrap(src, width, ""), "\n")
	}

	lines := strings.Split(out, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(ansi.Strip(line), " ")
	}

	return lines
}

func (c *Chat) thoughtFooter(d time.Duration) []string {
	title := c.palette.Fg(style.FgSubtle, "Thought for ")

	return prefixed([]string{"", title + c.palette.Fg(style.FgSubtle, formatDuration(d))}, strings.Repeat(" ", messagePad))
}
