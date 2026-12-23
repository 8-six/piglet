package chat

// A skill PiG invoked, drawn as a card: its name, and its instructions once it is open.

import (
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

// skillLabel starts PiG's block of an invoked skill: "[skill] deploy (ctrl+o to expand)", or the label, the name and
// the skill's text on rows of their own once it is open.
const skillLabel = "[skill]"

// skillBlock reads the name of an invoked skill and, when it is open, the rows of its text.
func skillBlock(n fe.Lines) (name string, body []string, ok bool) {
	rows := make([]string, len(n.Lines))
	for i, line := range n.Lines {
		rows[i] = strings.TrimRight(ansi.Strip(line), " ")
	}

	rows = squeeze(rows)
	if len(rows) == 0 {
		return "", nil, false
	}

	head, found := strings.CutPrefix(strings.TrimSpace(rows[0]), skillLabel)
	if !found {
		return "", nil, false
	}

	if name, _, _ = strings.Cut(strings.TrimSpace(head), " ("); name != "" {
		return name, nil, true
	}

	if rows = squeeze(rows[1:]); len(rows) == 0 {
		return "", nil, false
	}

	return strings.TrimSpace(rows[0]), squeeze(rows[1:]), true
}

// skillCard is the card of an invoked skill.
func (c *Chat) skillCard(name string, body []string, width int) []string {
	p := c.palette
	f := cardFrame{p: p, state: stateDone, width: width}
	head := p.Fg(style.TextMuted, icon.Skill.Lead()) + p.Bold(style.ToolTitle, "skill") + "  " + p.Fg(style.Text, name)
	out := append(make([]string, 0, 1+len(body)), f.row(head))

	for _, row := range body {
		out = append(out, f.row(p.Fg(style.ToolOutput, strings.TrimPrefix(row, " ")))) // PiG's box has one cell of padding
	}

	return out
}
