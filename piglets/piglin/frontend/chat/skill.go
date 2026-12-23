// A skill PiG invoked, drawn in the chat as its name over its contents rendered as Markdown.

package chat

import (
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/style"
)

// skillSource returns a skill's name and source from its view lines.
func skillSource(lines fe.Lines) (name, content string, ok bool) {
	if lines.View == nil || lines.View.Root.Kind != fe.ViewKindSkillInvocation || lines.View.Root.Text == "" {
		return "", "", false
	}

	return lines.View.Root.Name, lines.View.Root.Text, true
}

// skillLines draws a skill as its name over its contents rendered as Markdown at width cells, indented by two.
func (c *Chat) skillLines(width int, name, content string) []string {
	const pad = "  "

	body, err := c.md.Render(c.theme, max(1, width-len(pad)), content)
	if err != nil {
		body = content
	}

	lines := strings.Split(body, "\n")
	out := make([]string, 0, len(lines)+1)
	out = append(out, c.palette.Fg(style.Secondary, icon.Skill.Lead())+c.palette.Bold(style.FgBase, name))

	for _, line := range lines {
		out = append(out, pad+line)
	}

	return out
}
