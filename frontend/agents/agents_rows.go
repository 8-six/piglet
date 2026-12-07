package agents

import (
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

const (
	markCell  = 2
	idMin     = 8
	nameExtra = 2
	timeCell  = 7 // "1h05m"
	tokCell   = 7 // "12.3k"
	statCell  = 8 // "running"
)

const (
	noRuns   = "No subagents yet. The agent tool starts one, or mention a subagent mode with @ in the prompt."
	noModes  = "crush-agents did not report. It lists the modes it reads from ~/.pig/agent/agents and .pi/agents."
	emptyDim = style.FgMostSubtle
)

// listLines is the list page: the runs newest first, then the modes.
func (v *View) listLines(palette style.Palette, text, hover int) layout {
	var l layout

	items := v.items()
	v.Cursor = min(max(v.Cursor, 0), max(len(items)-1, 0))

	put := func(line string, item int) {
		if item >= 0 {
			l.itemLine = append(l.itemLine, len(l.lines))
		}

		l.lines = append(l.lines, line)
		l.rowAt = append(l.rowAt, dialog.ItemID(item))
	}

	put(dialog.SectionHeader(palette, "Subagents", text), -1)

	if len(v.Data.Runs) == 0 {
		for _, line := range wrapped(palette, emptyDim, noRuns, text) {
			put(line, -1)
		}
	}

	modesHeader := false

	for i, it := range items {
		if !it.isRun && !modesHeader {
			modesHeader = true

			put("", -1)
			put(dialog.SectionHeader(palette, "Agents", text), -1)
		}

		put(v.row(palette, it, text, i == v.Cursor, i == hover), i)
	}

	if len(v.Data.Modes) == 0 {
		put("", -1)

		for _, line := range wrapped(palette, emptyDim, noModes, text) {
			put(line, -1)
		}
	}

	return l
}

// row is one run or one mode, the focus mark first.
func (v *View) row(palette style.Palette, it item, text int, focused, hovered bool) string {
	var row string
	if it.isRun {
		row = v.runRow(palette, it.run, text-markCell)
	} else {
		row = modeRow(palette, it.mode, text-markCell)
	}

	return dialog.HighlightRow(palette, "  "+row, text, focused, hovered)
}

// runRow is "● id  task  status  tokens  time", the task taking the room the columns leave.
func (v *View) runRow(palette style.Palette, r Run, room int) string {
	status := palette.Fg(statusToken(r.Status), dialog.PadRight(r.Status, statCell))
	tokens := palette.Fg(style.FgMoreSubtle, dialog.PadLeft(Tokens(r.Tokens), tokCell))
	elapsed := palette.Fg(style.FgMoreSubtle, dialog.PadLeft(elapsedText(v, r), timeCell))
	id := palette.Fg(style.FgSubtle, dialog.PadRight(r.ID, idMin))

	fixed := 2 + idMin + 1 + statCell + 1 + tokCell + 1 + timeCell + 1
	task := dialog.PadRight(dialog.Cut(r.Description, max(room-fixed, 0)), max(room-fixed, 0))

	return palette.Fg(statusToken(r.Status), style.StatusDot) + " " + id + " " + palette.Fg(style.FgBase, task) +
		" " + status + " " + tokens + " " + elapsed
}

func elapsedText(v *View, r Run) string {
	if r.Started <= 0 {
		return ""
	}

	return Duration(r.Elapsed(v.Now))
}

// modeRow is "name  role  description", the active mode marked.
func modeRow(palette style.Palette, m Mode, room int) string {
	name := palette.Fg(style.FgBase, dialog.PadRight(m.Name, idMin+nameExtra))
	role := palette.Fg(style.FgMoreSubtle, dialog.PadRight(m.Role, idMin))
	active := ""

	if m.Active {
		active = " " + palette.Fg(style.Success, "active")
	}

	left := idMin + nameExtra + 1 + idMin + 1 + ansi.StringWidth(ansi.Strip(active))
	desc := palette.Fg(style.FgMoreSubtle, dialog.Cut(m.Description, max(room-left, 0)))

	return name + " " + role + " " + desc + active
}

// statusToken is the colour of a run's status; the glyph is the same for all.
func statusToken(status string) style.Token {
	switch status {
	case Running:
		return style.Info
	case Done:
		return style.Success
	case Failed:
		return style.Error
	case Queued:
		return style.Warning
	default:
		return style.FgMostSubtle
	}
}
