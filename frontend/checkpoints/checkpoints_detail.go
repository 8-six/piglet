package checkpoints

import (
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

const keyWidth = 8

// skippedMarkWidth is the warning glyph and the space after it, in front of a skipped path.
const skippedMarkWidth = 2

// detailLines is the page of one checkpoint: its prompt, time, count and size, then one row per file with what was done
// to it.
func (v *View) detailLines(palette style.Palette, text, hover int) layout {
	cp, undone, ok := v.Data.ByID(v.focus)
	if !ok {
		return layout{}
	}

	state := ""
	if undone {
		state = " (undone, r redoes the first undone one)"
	}

	var l layout

	put := func(line string, item int) {
		if item >= 0 {
			l.itemLine = append(l.itemLine, len(l.lines))
		}

		l.lines = append(l.lines, line)
		l.rowAt = append(l.rowAt, dialog.ItemID(item))
	}

	header := []string{
		dialog.KeyValue(palette, "Prompt", cut(cp.Label, text-keyWidth-1), keyWidth),
		dialog.KeyValue(palette, "Time", Clock(cp.Time)+ageSuffix(cp, v), keyWidth),
		dialog.KeyValue(palette, "Files",
			Plural(len(cp.Files), "file")+" "+style.DetailSeparator+" "+Size(cp.Size)+state, keyWidth),
		"",
		dialog.SectionHeader(palette, "Files", text),
	}

	for _, line := range header {
		put(line, -1)
	}

	v.file = min(max(v.file, 0), max(len(cp.Files)-1, 0))

	width := 0
	for _, f := range cp.Files {
		width = max(width, len(f.Change))
	}

	for i, f := range cp.Files {
		size := Size(f.Size)
		room := text - focusMarkWidth - 2 - width - 1 - 1 - ansi.StringWidth(size)

		path := palette.Fg(style.FgBase, dialog.PadRight(cut(f.Path, room), max(room, 1)))
		change := palette.Fg(changeToken(f.Change), dialog.PadRight(f.Change, width))
		row := palette.Fg(changeToken(f.Change), style.StatusDot) + " " + change + " " + path + " " +
			palette.Fg(style.FgMoreSubtle, size)

		put(dialog.HighlightRow(palette, "  "+row, text, i == v.file, i == hover), i)
	}

	for _, k := range cp.Skipped {
		path := cut(k.Path, text-skippedMarkWidth)

		put(palette.Fg(style.FgMostSubtle, style.WarningIcon+" "+path+" "+style.EmDash+" "+k.Reason), -1)
	}

	return l
}

func ageSuffix(cp Checkpoint, v *View) string {
	if age := ageText(cp, v); age != "" {
		return " (" + age + ")"
	}

	return ""
}

// changeToken is the colour of a kind of change; the glyph is the same for all.
func changeToken(change string) style.Token {
	switch change {
	case "created":
		return style.Success
	case "modified":
		return style.Warning
	case "deleted":
		return style.Error
	default:
		return style.FgMostSubtle
	}
}
