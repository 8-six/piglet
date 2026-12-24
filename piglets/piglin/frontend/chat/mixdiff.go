package chat

// Edit diffs with line numbers, red removed and green added.

import (
	"slices"
	"strconv"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

// diffKind is what a diff row shows.
type diffKind int

const (
	diffContext diffKind = iota
	diffRemoved
	diffAdded
	diffGap  // the lines between two hunks
	diffHint // "… +N lines (ctrl+o to expand)"
)

// diffRow is one row of a drawn diff: its kind, its line number and its text.
type diffRow struct {
	kind   diffKind
	number int
	text   string
	cells  int // the width of the line number column
}

// paint draws the row: a removed or added line on a band as wide as the card, the context muted.
func (r diffRow) paint(p style.Palette, width int) string {
	num := strings.Repeat(" ", r.cells)
	if r.number > 0 {
		num = strconv.Itoa(r.number)
		num = strings.Repeat(" ", max(0, r.cells-len(num))) + num
	}

	switch r.kind {
	case diffRemoved:
		return p.Panel(style.DangerBg, p.Fg(style.TextSubtle, num)+p.Fg(style.Danger, " - "+r.text), width)
	case diffAdded:
		return p.Panel(style.SuccessBg, p.Fg(style.TextSubtle, num)+p.Fg(style.Success, " + "+r.text), width)
	case diffGap:
		return p.Fg(style.TextSubtle, strings.Repeat(" ", max(0, r.cells-1))+"  "+style.Ellipsis)
	case diffHint:
		return p.Fg(style.TextSubtle, r.text)
	case diffContext:
		return p.Fg(style.TextSubtle, num+"   ") + p.Fg(style.TextMuted, r.text)
	default:
		return ""
	}
}

// mixDiff is the diff rows of a finished edit, nil without one.
func (c *Chat) mixDiff(id string, card fe.ToolCard, width int) []diffRow {
	if card.Diff == nil || card.Status != fe.ToolDone {
		return nil
	}

	rows := parsePatch(card.Diff.Text)
	if len(rows) == 0 {
		return nil
	}

	cells := 1
	for _, r := range rows {
		cells = max(cells, len(strconv.Itoa(r.number)))
	}

	for i := range rows {
		rows[i].cells = cells
		rows[i].text = ansi.Truncate(rows[i].text, max(0, width-cells-3), style.Ellipsis) //nolint:mnd // " + "
	}

	if c.expanded[id] || card.Expanded {
		return rows
	}

	keep := 2 * limit(c.toolRows) //nolint:mnd // a diff is the point of an edit: it gets twice an output's rows
	if len(rows) <= keep {
		return rows
	}

	return append(slices.Clone(rows[:keep]), diffRow{kind: diffHint, text: hiddenHint(len(rows) - keep)})
}

// parsePatch reads a unified diff into numbered rows.
//
//nolint:cyclop // a unified diff reader, one branch per line kind
func parsePatch(text string) []diffRow {
	var (
		rows       []diffRow
		old, fresh int
		hunks      int
	)

	for line := range strings.SplitSeq(strings.ReplaceAll(text, "\t", "    "), "\n") {
		switch {
		case strings.HasPrefix(line, "@@"):
			o, n, ok := hunkStart(line)
			if !ok {
				continue
			}

			if hunks > 0 {
				rows = append(rows, diffRow{kind: diffGap})
			}

			hunks++
			old, fresh = o, n
		case hunks == 0, strings.HasPrefix(line, "\\"):
			// file headers before the first hunk, and "\ No newline at end of file"
		case strings.HasPrefix(line, "-"):
			rows = append(rows, diffRow{kind: diffRemoved, number: old, text: line[1:]})
			old++
		case strings.HasPrefix(line, "+"):
			rows = append(rows, diffRow{kind: diffAdded, number: fresh, text: line[1:]})
			fresh++
		case strings.HasPrefix(line, " "):
			rows = append(rows, diffRow{kind: diffContext, number: fresh, text: line[1:]})
			old++
			fresh++
		default:
		}
	}

	blank := func(r diffRow) bool { return r.kind == diffContext && strings.TrimSpace(r.text) == "" }
	for len(rows) > 0 && blank(rows[0]) {
		rows = rows[1:]
	}

	for len(rows) > 0 && blank(rows[len(rows)-1]) {
		rows = rows[:len(rows)-1]
	}

	return rows
}

// hunkStart reads "@@ -12,3 +12,4 @@" into the first line of the hunk in the old and the new file.
func hunkStart(line string) (old, fresh int, ok bool) {
	fields := strings.Fields(line)
	if len(fields) < 3 { //nolint:mnd // "@@", "-a,b", "+c,d"
		return 0, 0, false
	}

	num := func(field, sign string) (int, bool) {
		field, found := strings.CutPrefix(field, sign)
		if !found {
			return 0, false
		}

		start, _, _ := strings.Cut(field, ",")
		n, err := strconv.Atoi(start)

		return n, err == nil
	}

	old, okOld := num(fields[1], "-")
	fresh, okNew := num(fields[2], "+")

	return old, fresh, okOld && okNew
}
