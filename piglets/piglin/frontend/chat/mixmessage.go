package chat

// User prompts after "›", replies as plain text.

import (
	"strconv"
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

// mixUser is the user's message: "› " in the accent before the first row, the rest lined up under it, no background.
func (c *Chat) mixUser(text string, width int) []string {
	panel := max(1, width-2*mixPad)
	body, code := c.typedRows(min(panel, maxText), panel, strings.TrimRight(c.chipText(text), " \n"))
	body = c.chipLines(body)
	prompt := c.palette.Bold(style.Accent, icon.Prompt.String()) + " "
	pad := strings.Repeat(" ", mixPad)

	out := make([]string, 0, len(body))

	for i, row := range body {
		lead := pad
		if i == 0 {
			lead = prompt
		}

		if code[i] {
			row = c.codeRow(row, panel)
		}

		out = append(out, lead+c.palette.Fg(style.Text, row))
	}

	return out
}

// mixAssistant is the agent's reply as plain text, with no background; a code block is a panel of its own.
func (c *Chat) mixAssistant(text string, width int) []string {
	inner := max(1, width-2*mixPad)
	rows, code := c.mixMarkdown(min(inner, maxText), inner, text)
	pad := strings.Repeat(" ", mixPad)

	out := make([]string, 0, len(rows))

	for i, row := range rows {
		if code[i] {
			row = c.codeRow(row, inner)
		}

		out = append(out, pad+row)
	}

	return out
}

// typedRows is what the user typed, with its line breaks and indents. Only fenced code is Markdown.
func (c *Chat) typedRows(width, panel int, text string) (rows []string, code []bool) {
	add := func(isCode bool, more ...string) {
		if len(code) > 0 && code[len(code)-1] != isCode && rows[len(rows)-1] != "" && more[0] != "" {
			rows, code = append(rows, ""), append(code, false)
		}

		for _, row := range more {
			rows, code = append(rows, row), append(code, isCode)
		}
	}

	text, blocks := cutCode(strings.TrimLeft(text, "\n"))

	for line := range strings.SplitSeq(text, "\n") {
		mark, found := strings.CutPrefix(strings.TrimSpace(line), codeMark)

		at, err := strconv.Atoi(mark)
		if found && err == nil && at < len(blocks) {
			add(true, c.codeLines(blocks[at], panel)...)
		} else if fenceLine.FindString(line) == "" {
			add(false, strings.Split(ansi.Wrap(strings.ReplaceAll(line, "\t", codeTab), width, ""), "\n")...)
		}
	}

	return rows, code
}

// mixTurnFooter is the model, when known, and the figures, muted, after the turn's last reply.
func (c *Chat) mixTurnFooter(model Model, usage *fe.TurnUsage, width int) []string {
	p := c.palette
	sep := p.Fg(style.FgMoreSubtle, " "+style.DetailSeparator+" ")

	var parts []string
	if model.Name != "" {
		parts = append(parts, ModelSpec(p, model.Provider, model.Name))
	}

	for _, figure := range turnFigures(usage) {
		parts = append(parts, p.Fg(style.FgMoreSubtle, figure))
	}

	return []string{strings.Repeat(" ", mixPad) + fitParts(parts, sep, textWidth(width))}
}

// fitParts joins the parts that fit in room, which go whole; only the first is ever cut.
func fitParts(parts []string, sep string, room int) string {
	text := ansi.Truncate(parts[0], room, style.Ellipsis)

	for _, part := range parts[1:] {
		if ansi.StringWidth(text+sep+part) > room {
			break
		}

		text += sep + part
	}

	return text
}

// ModelSpec is "provider/model", the provider muted.
func ModelSpec(p style.Palette, provider, model string) string {
	if before, after, found := strings.Cut(model, "/"); found {
		provider, model = before, after
	}

	if provider == "" {
		return p.Fg(style.Text, model)
	}

	return p.Fg(style.TextMuted, provider+"/") + p.Fg(style.Text, model)
}
