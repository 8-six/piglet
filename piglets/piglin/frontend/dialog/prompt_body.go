package dialog

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

// Body is the part of the call that a prompt shows: the first row, the last first row there is, and the rows that fit.
type Body struct {
	Top, Last, Page int
}

// rows are the call and the question above the choices, which take below rows. What is approved must show, so long text
// wraps, and what does not fit scrolls.
func (a Ask) rows(palette style.Palette, v View, below int) ([]string, Body) {
	head, lines := []string(nil), a.subjectRows(palette, v.Width)
	most := maxSubjectRows

	if a.Preview != "" {
		head, lines, most = lines, a.previewRows(palette, v.Width), max(maxSubjectRows, v.Rows/2) //nolint:mnd // half
	}

	const questionRows = 2 // a blank row and the question

	room := max(1, min(most, v.Rows-below-questionRows-len(head)))
	body := Body{Page: room, Last: max(0, len(lines)-room)}
	body.Top = min(max(0, v.Top), body.Last)
	question := palette.Fg(style.Text, "Do you want to proceed?")

	switch {
	case body.Last == 0:
	case body.Top == 0 && a.Preview == "" && room >= minElided:
		lines = elided(palette, lines, room)
	default:
		at := fmt.Sprintf("rows %d-%d of %d", body.Top+1, body.Top+room, len(lines))
		question += "  " + palette.Fg(style.TextMuted, at)
		lines = lines[body.Top : body.Top+room]
	}

	return slices.Concat(head, lines, []string{"", question}), body
}

const (
	maxSubjectRows = 12
	minElided      = 3 // a first row, the marker and a last row
)

// elided keeps the first and last rows of a command, whose end matters as much as its start.
func elided(palette style.Palette, lines []string, room int) []string {
	tail := (room - 1) / 2 //nolint:mnd // half of the rows beside the marker
	head := room - 1 - tail
	marker := style.Ellipsis + " " + strconv.Itoa(len(lines)-head-tail) + " rows hidden"

	return slices.Concat(lines[:head], []string{" " + palette.Fg(style.Warning, marker)}, lines[len(lines)-tail:])
}

// subjectRows are what the call acts on, a command or a path, wrapped to width.
func (a Ask) subjectRows(palette style.Palette, width int) []string {
	text := a.Subject
	if a.Tool == toolBash {
		text = "$ " + text
	}

	const sides = 2 // the code padding

	room := max(1, width-sides)
	lines := strings.Split(ansi.Hardwrap(text, room, true), "\n")

	for i, line := range lines {
		lines[i] = palette.Panel(style.Surface, " "+palette.Fg(style.Text, line)+" ", room+sides)
	}

	return lines
}

// previewRows are the lines of the change, wrapped to width: red removed and green added.
func (a Ask) previewRows(palette style.Palette, width int) []string {
	var rows []string

	for line := range strings.SplitSeq(a.Preview, "\n") {
		token, band := style.Text, style.Token("")

		if a.Tool != "write" {
			switch {
			case strings.HasPrefix(line, "- "):
				token, band = style.Danger, style.DangerBg
			case strings.HasPrefix(line, "+ "):
				token, band = style.Success, style.SuccessBg
			default:
				token = style.TextMuted
			}
		}

		for row := range strings.SplitSeq(ansi.Hardwrap(line, max(1, width-1), true), "\n") {
			row = " " + palette.Fg(token, row)
			if band != "" {
				row = palette.Panel(band, row, width)
			}

			rows = append(rows, row)
		}
	}

	return rows
}
