package chat

import (
	"regexp"
	"strings"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/format"
	"github.com/8-six/piglin/frontend/states"
	"github.com/8-six/piglin/frontend/style"
)

// toastLines draws a toast: the /goal status notice as the shared key/value block, anything else as a dim notice.
func (c *Chat) toastLines(n fe.Toast, width int) []string {
	inner := max(1, textWidth(width)-messagePad)
	if lines, ok := goalStatusRows(c.palette, n.Text, inner); ok {
		return prefixed(lines, strings.Repeat(" ", messagePad))
	}

	if message, failed := strings.CutPrefix(n.Text, compactionFailed); failed || n.Level == fe.ToastError {
		return states.Error(c.palette, "Error", message, textWidth(width))
	}

	lines := strings.Split(ansi.Wrap(n.Text, inner, ""), "\n")
	for i := range lines {
		lines[i] = c.palette.Fg(style.FgSubtle, lines[i])
	}

	return prefixed(lines, strings.Repeat(" ", messagePad))
}

// compactionFailed starts the notice of a /compact that could not run; PiG sends it with the level of a plain notice.
const compactionFailed = "Compaction failed: "

// thinkingLines draws reasoning collapsed behind a bar.
func (c *Chat) thinkingLines(id string, t fe.Thinking, width int, duration time.Duration) []string {
	inner := max(1, textWidth(width)-messagePad)
	bar := c.palette.Fg(style.TextSubtle, style.BorderThin)

	label := thinkingLabel(t, duration)

	if t.Hidden {
		return prefixed([]string{c.palette.Fg(style.TextMuted, label)}, strings.Repeat(" ", messagePad))
	}

	text := readableThinking(t.Text)
	if text == "" {
		if !t.Streaming {
			return nil
		}

		return prefixed([]string{c.palette.Fg(style.TextMuted, label)}, strings.Repeat(" ", messagePad))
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

func thinkingLabel(t fe.Thinking, duration time.Duration) string {
	switch {
	case t.Streaming:
		return "Thinking" + style.Ellipsis
	case duration > 0:
		return "Thought for " + format.Duration(duration)
	default:
		return "Thought"
	}
}

// readableThinking removes encrypted reasoning tokens ("rt1.0.<base64>").
func readableThinking(text string) string {
	return strings.TrimSpace(opaqueReasoning.ReplaceAllString(text, ""))
}

// opaqueReasoning matches an encrypted reasoning token: "rt", a version, and its base64 body.
var opaqueReasoning = regexp.MustCompile(`rt\d+\.\d+\.[A-Za-z0-9+/=]+`)

// plainMarkdown lays out Markdown without color.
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
