package agents

import (
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/format"
	"github.com/8-six/truffle/frontend/style"
)

const (
	markCell    = 2
	idMin       = 8
	roleMin     = 7 // "primary"
	columnShare = 4 // a measured column takes at most a quarter of the row
	activeMark  = "active"
	timeCell    = 7 // "1h05m"
	tokCell     = 7 // "12.3k"
	statCell    = 8 // "running"
)

const (
	noRuns   = "No subagents yet. The agent tool starts one, or mention a subagent mode with @ in the prompt."
	noModes  = "pig-durable did not report. It lists the modes it reads from ~/.pig/agent/agents and .pi/agents."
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
	cols := v.columns(text - markCell)

	for i, it := range items {
		if !it.isRun && !modesHeader {
			modesHeader = true

			put("", -1)
			put(dialog.SectionHeader(palette, "Agents", text), -1)
		}

		put(v.row(palette, it, text, cols, i == v.Cursor, i == hover), i)
	}

	if len(v.Data.Modes) == 0 {
		put("", -1)

		for _, line := range wrapped(palette, emptyDim, noModes, text) {
			put(line, -1)
		}
	}

	return l
}

// columns are the widths of the list's text columns, measured from what they hold so a long name such as
// "investigate" widens its column for every row instead of pushing its own row out of line. Each is capped so the
// description keeps room.
type columns struct{ id, name, role int }

func (v *View) columns(room int) columns {
	c := columns{id: idMin, name: idMin, role: roleMin}

	for _, r := range v.Data.Runs {
		c.id = max(c.id, ansi.StringWidth(r.ID))
	}

	for _, m := range v.Data.Modes {
		c.name = max(c.name, ansi.StringWidth(m.Name))
		c.role = max(c.role, ansi.StringWidth(m.Role))
	}

	limit := max(idMin, room/columnShare)

	return columns{id: min(c.id, limit), name: min(c.name, limit), role: min(c.role, limit)}
}

// row is one run or one mode, the focus mark first.
func (v *View) row(palette style.Palette, it item, text int, cols columns, focused, hovered bool) string {
	var row string
	if it.isRun {
		row = v.runRow(palette, it.run, text-markCell, cols.id)
	} else {
		row = modeRow(palette, it.mode, text-markCell, cols)
	}

	return dialog.HighlightRow(palette, "  "+row, text, focused, hovered)
}

// runRow is "● id  task  status  tokens  time", the task taking the room the columns leave; idWidth keeps the columns
// aligned when run ids differ in length.
func (v *View) runRow(palette style.Palette, r Run, room, idWidth int) string {
	status := palette.Fg(style.Status(r.Status).Token, dialog.PadRight(r.Status, statCell))
	tokens := palette.Fg(style.FgMoreSubtle, dialog.PadLeft(Tokens(r.Tokens), tokCell))
	elapsed := palette.Fg(style.FgMoreSubtle, dialog.PadLeft(elapsedText(v, r), timeCell))
	id := palette.Fg(style.FgSubtle, dialog.PadRight(dialog.Cut(r.ID, idWidth), idWidth))

	fixed := 2 + idWidth + 1 + statCell + 1 + tokCell + 1 + timeCell + 1
	task := dialog.PadRight(dialog.Cut(r.Description, max(room-fixed, 0)), max(room-fixed, 0))

	spec := style.Status(r.Status)

	return palette.Fg(spec.Token, spec.Glyph) + " " + id + " " + palette.Fg(style.FgBase, task) +
		" " + status + " " + tokens + " " + elapsed
}

func elapsedText(v *View, r Run) string {
	if r.Started <= 0 {
		return ""
	}

	return format.Duration(r.Elapsed(v.Now))
}

// modeRow is "name  role  description  active": the name and role columns as wide as cols says for every mode, and
// the active mark at the right edge, so the descriptions start in one column.
func modeRow(palette style.Palette, m Mode, room int, cols columns) string {
	name := palette.Fg(style.FgBase, dialog.PadRight(dialog.Cut(m.Name, cols.name), cols.name))
	role := palette.Fg(style.FgMoreSubtle, dialog.PadRight(dialog.Cut(m.Role, cols.role), cols.role))
	active := ""

	if m.Active {
		active = " " + palette.Fg(style.Success, activeMark)
	}

	descRoom := max(room-cols.name-1-cols.role-1-ansi.StringWidth(active), 0)
	desc := dialog.Cut(m.Description, descRoom)

	if active != "" {
		desc = dialog.PadRight(desc, descRoom)
	}

	return name + " " + role + " " + palette.Fg(style.FgMoreSubtle, desc) + active
}

// hits names the item rows in view; a detail page has none.
func (v *View) hits(l layout) *dialog.ListHit {
	if v.Detailed() {
		return nil
	}

	return v.Hits(l.rowAt)
}
