package chat

import (
	"regexp"
	"strings"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/format"
	"github.com/8-six/truffle/frontend/style"
)

// toastLines draws a toast: the /goal status notice as the shared key/value block, anything else as a dim notice.
func (c *Chat) toastLines(n fe.Toast, width int) []string {
	inner := max(1, textWidth(width)-messagePad)
	if lines, ok := goalStatusRows(c.palette, n.Text, inner); ok {
		return prefixed(lines, strings.Repeat(" ", messagePad))
	}

	lines := strings.Split(ansi.Wrap(n.Text, inner, ""), "\n")
	for i := range lines {
		lines[i] = c.palette.Fg(style.FgSubtle, lines[i])
	}

	return prefixed(lines, strings.Repeat(" ", messagePad))
}

// thinkingLines draws reasoning as a collapsed transcript block: a muted `Thought for 1s` header and muted body behind
// a subtle bar, with no full-width band.
func (c *Chat) thinkingLines(id string, t fe.Thinking, width int, duration time.Duration) []string {
	inner := max(1, textWidth(width)-messagePad)
	bar := c.palette.Fg(style.TextSubtle, style.BorderThin)

	if t.Hidden {
		return prefixed([]string{c.palette.Fg(style.TextMuted, "Thinking...")}, strings.Repeat(" ", messagePad))
	}

	text := readableThinking(t.Text)
	if text == "" {
		if !t.Streaming {
			return nil
		}

		return prefixed([]string{c.palette.Fg(style.TextMuted, "Thinking...")}, strings.Repeat(" ", messagePad))
	}

	label := "Thinking..."
	if !t.Streaming && duration > 0 {
		label = "Thought for " + format.Duration(duration)
	}

	header := bar + " " + c.palette.Fg(style.TextMuted, label)
	lines := c.plainMarkdown(inner, text)

	if !c.expanded[id] {
		kept, hidden := collapseTail(lines, limit(c.thinkingRows))
		if hidden > 0 {
			lines = append([]string{c.palette.Fg(style.TextMuted, hiddenHint(hidden)), ""}, kept...)
		}
	}

	for i, line := range lines {
		lines[i] = bar + " " + c.palette.Fg(style.TextMuted, line)
	}

	return append([]string{header}, lines...)
}

// readableThinking is the reasoning a person can read: the text without the encrypted reasoning tokens some providers
// stream in the same field ("rt1.0.<base64>" in delta.reasoning).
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

// clickMarker is the text every expand hint carries.
const clickMarker = "to expand"
