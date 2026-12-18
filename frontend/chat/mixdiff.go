package chat

// An edit's diff in the mixed look (TRUFFLE_STYLE=mix), as Claude Code draws one: the line numbers in a gutter, the
// removed lines on red, the added ones on green, the context on the card's own panel. A prototype, not part of the
// shipped frontend.

import (
	"slices"
	"strconv"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/style"
)

const diffShare = 22 // how far a removed or added row moves from the background toward red or green, in percent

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

// paint draws the row in width cells in the card's design. Pi and the rail colour a change's text as Pi's diffs do;
// zen puts it on red or green behind a bar of the colour, and the rest on the card's panel.
func (r diffRow) paint(p style.Palette, design string, panel style.Token, width int) string {
	num := strings.Repeat(" ", r.cells)
	if r.number > 0 {
		num = strconv.Itoa(r.number)
		num = strings.Repeat(" ", max(0, r.cells-len(num))) + num
	}

	zen := design == style.CardsZen

	// Context rows are drawn after the switch.
	//exhaustive:ignore
	switch r.kind {
	case diffRemoved:
		if zen {
			return p.Bg(style.DiffRemoved, " ") + p.TintToward(style.Error, diffShare,
				" "+p.Fg(style.DiffRemoved, num+" ")+p.Fg(style.Text, r.text), max(0, width-1))
		}

		return p.Fg(style.DiffRemoved, num+" - "+r.text)
	case diffAdded:
		if zen {
			return p.Bg(style.DiffAdded, " ") + p.TintToward(style.Success, diffShare,
				" "+p.Fg(style.DiffAdded, num+" ")+p.Fg(style.Text, r.text), max(0, width-1))
		}

		return p.Fg(style.DiffAdded, num+" + "+r.text)
	case diffGap:
		row := p.Fg(style.TextSubtle, strings.Repeat(" ", max(0, r.cells-1))+"  ...")
		if zen {
			return p.Panel(panel, row, width)
		}

		return row
	case diffHint:
		row := p.Fg(style.TextSubtle, r.text)
		if zen {
			return p.Panel(panel, " "+row, width)
		}

		return row
	default: // context
	}

	if zen {
		return p.Panel(panel, " "+p.Fg(style.TextSubtle, num+" ")+p.Fg(style.DiffContext, r.text), width)
	}

	return p.Fg(style.TextSubtle, num+"   ") + p.Fg(style.DiffContext, r.text)
}

// mixDiff is the rows of a finished edit's diff, cut to the card's row limit until it is expanded; nil for a card with
// no diff, which draws its body instead.
func (c *Chat) mixDiff(id string, card fe.ToolCard, width int, _ painter) []diffRow {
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

// parsePatch reads a unified diff into rows: each hunk's lines numbered in the new file, a removed line in the old
// one, and a gap row between hunks. File headers are skipped.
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
