package agents

import (
	"slices"
	"strings"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/style"
)

const modePageRows = 16

// titleInfo is the active mode, right of the title.
func (v *View) titleInfo(palette style.Palette) string {
	if v.Data.Mode == "" {
		return ""
	}

	return " " + palette.Fg(style.FgMostSubtle, "mode "+v.Data.Mode)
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

// detailLines is the page of the focused mode.
func (v *View) detailLines(palette style.Palette, text int) layout {
	m, ok := v.current()
	if !ok {
		return layout{}
	}

	return layout{lines: modePage(palette, m, text)}
}

// plain handles a printable key: the actions, q to leave and the reading keys.
func (v *View) plain(text string) Action {
	switch text {
	case "q":
		if v.back() {
			return Close
		}
	case "m":
		if m, ok := v.current(); ok && m.Primary() {
			return SwitchMode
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

	m, ok := v.current()
	if !ok || !m.Primary() {
		return base
	}

	return slices.Insert(slices.Clone(base), len(base)-1, hintMode)
}
