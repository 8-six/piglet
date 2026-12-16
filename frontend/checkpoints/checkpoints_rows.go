package checkpoints

import (
	"strconv"
	"strings"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

const (
	idMin    = 3 // "#12"
	ageWidth = 7 // "42s ago"
	sizeCell = 9 // "123.4 KiB"
	fileCell = 8 // "100 files"
	labelMin = 12
)

const (
	focusMarkWidth = 2 // the focus glyph and a space, or two spaces

	checkpointsOff = "Checkpoints are off, or crush-checkpoints did not report. " +
		"Turn them on in the Checkpoints page of /settings."
	noCheckpoints = "No checkpoints yet. Each file the agent edits or writes is kept here, per prompt, before it changes."
)

// message is the page when there is nothing to list, in words.
func (v *View) message() string {
	switch {
	case !v.Data.Enabled && len(v.Data.Tools) == 0 && v.Data.Count() == 0:
		return checkpointsOff
	case v.Data.Count() == 0:
		return noCheckpoints
	default:
		return ""
	}
}

// listLines is the list page: the checkpoints newest first, then the undone ones a redo can reapply.
func (v *View) listLines(palette style.Palette, text, hover int) layout {
	var l layout

	if msg := v.message(); msg != "" && len(v.items()) == 0 {
		l.lines = dialog.Wrap(palette, style.FgMostSubtle, msg, text)

		return l
	}

	items := v.items()
	v.Cursor = min(max(v.Cursor, 0), max(len(items)-1, 0))

	put := func(line string, item int) {
		if item >= 0 {
			l.itemLine = append(l.itemLine, len(l.lines))
		}

		l.lines = append(l.lines, line)
		l.rowAt = append(l.rowAt, dialog.ItemID(item))
	}

	cols := v.columns(items, text)
	undoneHeader := false

	if len(v.Data.Checkpoints) > 0 && len(v.Data.Undone) > 0 {
		put(dialog.SectionHeader(palette, "Checkpoints", text), -1)
	}

	for i, it := range items {
		if it.undone && !undoneHeader {
			undoneHeader = true

			if i > 0 {
				put("", -1)
			}

			put(dialog.SectionHeader(palette, "Undone", text), -1)
		}

		put(v.row(palette, it, cols, text, i == v.Cursor, i == hover), i)
	}

	if v.Data.Older > 0 {
		put("", -1)
		put(palette.Fg(style.FgMostSubtle, "And "+Plural(v.Data.Older, "older checkpoint")+" not listed"), -1)
	}

	return l
}

// columns are the widths the rows share: the id, the age, the file count and the size.
type columns struct{ id, age, files, size int }

func (v *View) columns(items []item, text int) columns {
	c := columns{id: idMin}

	for _, it := range items {
		c.id = max(c.id, len(strconv.Itoa(it.cp.ID))+1)
	}

	// The label keeps labelMin cells; the columns are added in the order they matter, each with its gap.
	room := text - focusMarkWidth - c.id - 1 - labelMin

	for _, col := range []struct {
		width int
		set   *int
	}{{ageWidth, &c.age}, {fileCell, &c.files}, {sizeCell, &c.size}} {
		if room >= col.width+1 {
			*col.set = col.width
			room -= col.width + 1
		}
	}

	return c
}

// row is one checkpoint: the focus mark, #id, its age, the prompt, then the file count and the size, the last columns
// dropping first on a narrow overlay.
func (v *View) row(palette style.Palette, it item, c columns, text int, focused, hovered bool) string {
	main, dim, id := style.FgBase, style.FgMoreSubtle, style.FgSubtle

	if it.undone {
		main, dim, id = style.FgMostSubtle, style.FgMostSubtle, style.FgMostSubtle
	}

	parts := []string{palette.Fg(id, dialog.PadRight("#"+strconv.Itoa(it.cp.ID), c.id))}
	room := text - focusMarkWidth - c.id - 1

	if c.age > 0 {
		parts = append(parts, palette.Fg(dim, dialog.PadRight(ageText(it.cp, v), c.age)))
		room -= c.age + 1
	}

	if c.files > 0 {
		room -= c.files + 1
	}

	if c.size > 0 {
		room -= c.size + 1
	}

	parts = append(parts, palette.Fg(main, dialog.PadRight(cut(it.cp.Label, room), room)))

	if c.files > 0 {
		parts = append(parts, palette.Fg(dim, dialog.PadLeft(Plural(len(it.cp.Files), "file"), c.files)))
	}

	if c.size > 0 {
		parts = append(parts, palette.Fg(dim, dialog.PadLeft(Size(it.cp.Size), c.size)))
	}

	return dialog.HighlightRow(palette, "  "+strings.Join(parts, " "), text, focused, hovered)
}

func ageText(cp Checkpoint, v *View) string {
	age := Age(cp.Time, v.Now)

	switch age {
	case "":
		return ""
	case "now":
		return "just now"
	default:
		return age + " ago"
	}
}
