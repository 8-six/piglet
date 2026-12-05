package dialog

import (
	"strings"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/style"
)

// SkillSource returns the skill's name and Markdown source when lines carry a skill-invocation view; PiG reports one
// only for components an extension drew.
func SkillSource(lines fe.Lines) (name, content string, ok bool) {
	if lines.View == nil || lines.View.Root.Kind != fe.ViewKindSkillInvocation || lines.View.Root.Text == "" {
		return "", "", false
	}

	return lines.View.Root.Name, lines.View.Root.Text, true
}

// SkillLines draws a skill as a `▲ name` header over its contents rendered as Markdown at width cells, indented by
// two. When rendering fails the source is shown as it is.
func SkillLines(palette style.Palette, md *style.Markdown, theme *fe.Theme, width int, name, content string) []string {
	const pad = "  "

	body, err := md.Render(theme, max(1, width-len(pad)), content)
	if err != nil {
		body = content
	}

	lines := strings.Split(body, "\n")
	out := make([]string, 0, len(lines)+1)
	out = append(out, palette.Fg(style.Secondary, style.SkillIcon)+" "+palette.Bold(style.FgBase, name))

	for _, line := range lines {
		out = append(out, pad+line)
	}

	return out
}
