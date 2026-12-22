package agents

import (
	"slices"
	"strconv"
	"strings"

	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/style"
)

const (
	runPageRows  = 24 // the detail lines before the task and the report
	modePageRows = 16
)

// titleInfo is the mode and the run count right of the title.
func (v *View) titleInfo(palette style.Palette) string {
	if v.Data.Mode == "" {
		return ""
	}

	return " " + palette.Fg(style.FgMostSubtle, v.Data.Summary())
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
	return dialog.Wrap(palette, token, s, width)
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

// plain handles a printable key: the actions, q to leave and the reading keys.
func (v *View) plain(text string) Action {
	switch text {
	case "q":
		if v.back() {
			return Close
		}
	case "m":
		if it, ok := v.current(); ok && !it.isRun && it.mode.Primary() {
			return SwitchMode
		}
	case "x":
		if it, ok := v.current(); ok && it.isRun && it.run.Live() {
			return StopRun
		}
	default:
		v.command(dialog.ReadingCommand(text))
	}

	return None
}

func (v *View) scrollPage(cmd dialog.Command) {
	switch cmd { //nolint:exhaustive // only the moves scroll
	case dialog.CmdUp:
		v.Scroll(-1)
	case dialog.CmdDown:
		v.Scroll(1)
	case dialog.CmdPageUp:
		v.Page(-1)
	case dialog.CmdPageDown:
		v.Page(1)
	case dialog.CmdTop:
		v.Top()
	case dialog.CmdBottom:
		v.Bottom()
	case dialog.CmdLeft:
		v.back()
	default:
	}
}

// hints are the footer keys of the page; the actions show only where they can act.
func (v *View) hints() []dialog.Hint {
	base := listHint
	if v.Detailed() {
		base = scrollHint
	}

	it, ok := v.current()
	if !ok {
		return base
	}

	out := slices.Clone(base[:len(base)-1])

	switch {
	case it.isRun && it.run.Live():
		out = append(out, hintStop)
	case !it.isRun && it.mode.Primary():
		out = append(out, hintMode)
	default:
	}

	return append(out, base[len(base)-1])
}
