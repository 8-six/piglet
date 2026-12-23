package agents

import (
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/style"
)

const (
	markCell    = 4 // the cursor and the dot of the mode in use
	nameMin     = 8
	roleMin     = 7 // "primary"
	columnShare = 4 // a measured column takes at most a quarter of the row
)

const (
	runsNote = "The subagents that run, and those that ended, are in alt+w."
	noModes  = "pig-durable did not report. It lists the modes it reads from ~/.config/piglin/agents and .pi/agents."
	emptyDim = style.FgMostSubtle
)

// listLines is the list page: the modes, then where the subagents are.
func (v *View) listLines(palette style.Palette, text, hover int) layout {
	var l layout

	v.Cursor = min(max(v.Cursor, 0), max(len(v.Data.Modes)-1, 0))

	put := func(line string, item int) {
		if item >= 0 {
			l.itemLine = append(l.itemLine, len(l.lines))
		}

		l.lines = append(l.lines, line)
		l.rowAt = append(l.rowAt, dialog.ItemID(item))
	}

	cols := v.columns(text - markCell)

	for i, m := range v.Data.Modes {
		row := modeMark(palette, m) + modeRow(palette, m, text-markCell, cols)
		put(dialog.HighlightRow(palette, row, text, i == v.Cursor, i == hover), i)
	}

	if len(v.Data.Modes) == 0 {
		for _, line := range wrapped(palette, emptyDim, noModes, text) {
			put(line, -1)
		}
	}

	put("", -1)

	for _, line := range wrapped(palette, emptyDim, runsNote, text) {
		put(line, -1)
	}

	return l
}

// columns are the text column widths, measured from the content and capped.
type columns struct{ name, role int }

func (v *View) columns(room int) columns {
	c := columns{name: nameMin, role: roleMin}

	for _, m := range v.Data.Modes {
		c.name = max(c.name, ansi.StringWidth(m.Name))
		c.role = max(c.role, ansi.StringWidth(m.Role))
	}

	limit := max(nameMin, room/columnShare)

	return columns{name: min(c.name, limit), role: min(c.role, limit)}
}

// modeMark is the cells before a mode: room for the cursor, then the dot of the mode in use.
func modeMark(palette style.Palette, m Mode) string {
	if m.Active {
		return "  " + palette.Fg(style.Accent, icon.Current.String()) + " "
	}

	return strings.Repeat(" ", markCell)
}

// modeRow is "name  role  description".
func modeRow(palette style.Palette, m Mode, room int, cols columns) string {
	name := palette.Fg(style.FgBase, dialog.PadRight(dialog.Cut(m.Name, cols.name), cols.name))
	role := palette.Fg(style.FgMoreSubtle, dialog.PadRight(dialog.Cut(m.Role, cols.role), cols.role))
	desc := dialog.Cut(m.Description, max(room-cols.name-1-cols.role-1, 0))

	return name + " " + role + " " + palette.Fg(style.FgMoreSubtle, desc)
}

// hits names the mode rows in view; a detail page has none.
func (v *View) hits(l layout) *dialog.ListHit {
	if v.Detailed() {
		return nil
	}

	return v.Hits(l.rowAt)
}
