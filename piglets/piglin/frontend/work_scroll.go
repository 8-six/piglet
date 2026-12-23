package frontend

import (
	"strconv"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/keys"
	"github.com/8-six/piglin/frontend/style"
)

const (
	workChromeRows = 10 // the rows of the card around its list: gap, borders, heading, "more" markers, blank rows
	workHeadRows   = 3  // the heading a details page keeps while its rows scroll
	minWorkRows    = 1
)

// workRoom is how many list rows a work page shows at the terminal's height.
func (s *session) workRoom() int {
	if s.rows <= 0 {
		return workListRows
	}

	return min(workListRows, max(minWorkRows, s.rows-workChromeRows))
}

// detailRoom is how many rows a details page shows under its heading: more than a list, as it is read whole.
func (s *session) detailRoom() int { return max(s.workRoom(), s.rows*2/3-workChromeRows) }

// workScrolls reports whether the open page scrolls its rows instead of moving a cursor.
func (s *session) workScrolls() bool { return s.workDetail || s.page() == pageTodos }

// moveWork moves the cursor or scrolls the page on a navigation key, and reports whether k is one.
func (s *session) moveWork(k keys.Key) bool {
	cmd := dialog.Bind(k)
	if k.Plain() {
		cmd = readingKeys[k.Text]
	} else if k.Ctrl || k.Alt || k.Shift {
		return false
	}

	switch cmd { //nolint:exhaustive // the other commands do not move
	case dialog.CmdUp:
		s.stepWork(-1)
	case dialog.CmdDown:
		s.stepWork(1)
	case dialog.CmdPageUp:
		s.stepWork(-s.workRoom())
	case dialog.CmdPageDown:
		s.stepWork(s.workRoom())
	case dialog.CmdTop:
		s.stepWork(-s.workRows - s.pageItems())
	case dialog.CmdBottom:
		s.stepWork(s.workRows + s.pageItems())
	default:
		return false
	}

	return true
}

// stepWork moves the cursor, or the first row shown of a page that scrolls, by delta.
func (s *session) stepWork(delta int) {
	if s.workScrolls() {
		s.workTop = max(0, s.workTop+delta) // scrollRows keeps it off the end

		return
	}

	s.workSel = min(max(0, s.pageItems()-1), max(0, s.workSel+delta))
}

// scrollRows is the part of rows in view from workTop on, with "n more" markers.
func (s *session) scrollRows(rows []string, room int) []string {
	s.workRows, s.workShown = len(rows), room
	s.workTop = max(0, min(s.workTop, len(rows)-room))
	to := min(len(rows), s.workTop+room)

	var out []string

	if s.workTop > 0 {
		out = append(out, s.moreRow(style.ArrowUp, s.workTop))
	}

	out = append(out, rows[s.workTop:to]...)

	if to < len(rows) {
		out = append(out, s.moreRow(style.ArrowDown, len(rows)-to))
	}

	return out
}

// detailRows scrolls a details page under its heading.
func (s *session) detailRows(rows []string) []string {
	return append(rows[:workHeadRows:workHeadRows], s.scrollRows(rows[workHeadRows:], s.detailRoom())...)
}

// moreRow is the marker of the rows out of view.
func (s *session) moreRow(arrow string, n int) string {
	return s.palette.Fg(style.FgMoreSubtle, "  "+arrow+" "+strconv.Itoa(n)+" more")
}
