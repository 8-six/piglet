package agents

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

const keyWidth = 9

const (
	runPageRows  = 24 // the detail lines before the task and the report
	modePageRows = 16
)

// detailLines is the page of the focused item.
func (v *View) detailLines(palette style.Palette, text int) layout {
	it, ok := v.current()
	if !ok {
		return layout{}
	}

	if it.isRun {
		return layout{lines: v.runPage(palette, it.run, text)}
	}

	return layout{lines: modePage(palette, it.mode, text)}
}

func (v *View) runPage(palette style.Palette, r Run, text int) []string {
	kv := func(key, value string) string {
		return dialog.KeyValue(palette, key, dialog.Cut(value, text-keyWidth-1), keyWidth)
	}

	lines := make([]string, 0, runPageRows)
	lines = append(lines,
		kv("Run", r.ID+" ("+r.Mode+")"),
		kv("Status", r.Status+" "+style.DetailSeparator+" "+Plural(r.Turns, "turn")+limit(r.MaxTurns)),
		kv("Time", elapsedText(v, r)),
		kv("Model", ModelName(r.Model, r.Thinking)),
		kv("Tokens", tokensText(r)),
	)

	if r.Tool != "" {
		lines = append(lines, kv("Tool", r.Tool))
	}

	if r.Branch != "" {
		lines = append(lines, kv("Branch", r.Branch))
	}

	if r.Error != "" {
		lines = append(lines, kv("Error", r.Error))
	}

	lines = append(lines, "", dialog.SectionHeader(palette, "Task", text))
	lines = append(lines, wrapped(palette, style.FgBase, firstText(r.Prompt, r.Description), text)...)
	lines = append(lines, "", dialog.SectionHeader(palette, "Report", text))

	if r.Report == "" {
		return append(lines, palette.Fg(emptyDim, "No report yet."))
	}

	return append(lines, wrapped(palette, style.FgBase, r.Report, text)...)
}

func modePage(palette style.Palette, m Mode, text int) []string {
	kv := func(key, value string) string {
		return dialog.KeyValue(palette, key, dialog.Cut(value, text-keyWidth-1), keyWidth)
	}

	role := m.Role
	if m.Active {
		role += " " + style.DetailSeparator + " active"
	}

	lines := make([]string, 0, modePageRows)
	lines = append(lines,
		kv("Name", m.Name), kv("Role", role), kv("Model", ModelName(m.Model, m.Thinking)),
		kv("Tools", listText(m.Tools, "all")), kv("Denied", listText(m.Denied, "none")),
		kv("Turns", turnsText(m.MaxTurns)), kv("Source", m.Source),
		"", dialog.SectionHeader(palette, "About", text),
	)

	return append(lines, wrapped(palette, style.FgBase, firstText(m.Description, "No description."), text)...)
}

// wrapped is s wrapped to width cells at word ends, one row per line, in the colour of token.
func wrapped(palette style.Palette, token style.Token, s string, width int) []string {
	rows := strings.Split(ansi.Wrap(strings.TrimSpace(s), max(width, 1), ""), "\n")

	for i, row := range rows {
		rows[i] = palette.Fg(token, row)
	}

	return rows
}

func firstText(values ...string) string {
	for _, s := range values {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}

	return ""
}

func listText(items []string, none string) string {
	if len(items) == 0 {
		return none
	}

	return strings.Join(items, ", ")
}

func turnsText(n int) string {
	if n <= 0 {
		return "from settings"
	}

	return Plural(n, "turn")
}

func limit(n int) string {
	if n <= 0 {
		return ""
	}

	return " of " + strconv.Itoa(n)
}

func tokensText(r Run) string {
	if r.Tokens <= 0 {
		return "none yet"
	}

	text := Tokens(r.Tokens) + " context"
	if r.Output > 0 {
		text += " " + style.DetailSeparator + " " + Tokens(r.Output) + " written"
	}

	return text
}
