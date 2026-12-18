package chat

// Messages in the mixed look (TRUFFLE_STYLE=mix), as Claude Code and pi-style set them: the user's prompt as plain text
// behind an accent "›", the agent's reply on the Surface panel. A prototype, not part of the shipped frontend.

import (
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/style"
)

// mixUser is the user's message: "› " in the accent before the first row, the rest lined up under it, no background.
func (c *Chat) mixUser(text string, width int) []string {
	room := max(1, textWidth(width)-messagePad)
	body, code := c.mixMarkdown(room, strings.TrimSpace(c.chipText(text)))
	body = c.chipLines(body)
	prompt := strings.Repeat(" ", mixPad-1) + c.palette.Bold(style.Accent, "›") + " "
	pad := strings.Repeat(" ", mixPad+1)

	out := make([]string, 0, len(body))

	for i, row := range body {
		lead := pad
		if i == 0 {
			lead = prompt
		}

		if code[i] {
			row = c.codeRow(row, max(1, width-mixPad-1-mixPad))
		}

		out = append(out, lead+c.palette.Fg(style.Text, row))
	}

	return out
}

// mixAssistant is the agent's reply on the Surface panel, with a blank row of panel above and below it as Pi's Box
// pads a message; a code block is a panel of its own inside it.
func (c *Chat) mixAssistant(text string, width int) []string {
	inner := max(1, width-2*mixPad)
	rows, code := c.mixMarkdown(max(1, min(inner, maxText)), text)
	pad := strings.Repeat(" ", mixPad)
	edge := c.palette.Panel(style.Surface, pad, mixPad)
	blank := c.palette.Panel(style.Surface, "", width)

	out := make([]string, 0, len(rows)+2) //nolint:mnd // the blank rows above and below
	out = append(out, blank)

	for i, row := range rows {
		if code[i] {
			out = append(out, edge+c.codeRow(row, inner)+edge)

			continue
		}

		out = append(out, c.palette.Panel(style.Surface, pad+row, width))
	}

	return append(out, blank)
}

// mixTurnFooter is "test-faux/faux-1 · in 2s · 41 tok/s · in 3.1k · out 120", muted, after the turn's last reply.
func (c *Chat) mixTurnFooter(usage *fe.TurnUsage, width int) []string {
	p := c.palette
	sep := p.Fg(style.FgMoreSubtle, " "+style.DetailSeparator+" ")
	text := ModelSpec(p, c.footer.Provider, c.footer.Model) + sep +
		p.Fg(style.FgMoreSubtle, strings.Join(turnFigures(usage), " "+style.DetailSeparator+" "))

	return []string{ansi.Truncate(strings.Repeat(" ", mixPad)+text, width, style.Ellipsis)}
}

// ModelSpec is "provider/model" as the model picker spells it: the provider muted, the model's id in the text colour.
// model may already hold the provider, as the footer's model does.
func ModelSpec(p style.Palette, provider, model string) string {
	if before, after, found := strings.Cut(model, "/"); found {
		provider, model = before, after
	}

	if provider == "" {
		return p.Fg(style.Text, model)
	}

	return p.Fg(style.TextMuted, provider+"/") + p.Fg(style.Text, model)
}
