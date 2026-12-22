package dialog

import (
	"slices"
	"strings"

	"github.com/8-six/truffle/frontend/style"
)

// Pane is the scrolling window of an overlay page drawn as prepared lines, shared by the overlays that lay their pages
// out themselves (agents, quota).
type Pane struct {
	offset, rows, total int
	follow              bool
}

// Fit sets the page to total lines in an overlay of height rows and returns how many of them show.
func (p *Pane) Fit(total, height int) int {
	p.total, p.rows = total, FitView(total, height)

	return p.rows
}

// Scroll moves the content by delta rows, within the page.
func (p *Pane) Scroll(delta int) {
	p.follow = false
	p.offset = min(max(p.offset+delta, 0), max(0, p.total-p.rows))
}

// Page scrolls by whole pages, keeping one row of the last page in view.
func (p *Pane) Page(pages int) { p.Scroll(pages * max(1, p.rows-1)) }

// Top jumps to the first row.
func (p *Pane) Top() { p.Scroll(-p.total) }

// Bottom jumps to the last row.
func (p *Pane) Bottom() { p.Scroll(p.total) }

// Rewind goes back to the first row without following a cursor, for a page that just changed.
func (p *Pane) Rewind() { p.offset = 0 }

// Jump shows line at the top, without following a cursor.
func (p *Pane) Jump(line int) { p.offset, p.follow = line, false }

// Restart goes back to the first row and follows the cursor, for a freshly opened page.
func (p *Pane) Restart() { p.offset, p.follow = 0, true }

// Follow makes the next Reveal scroll the focused item into view; a cursor move calls it.
func (p *Pane) Follow() { p.follow = true }

// Offset is the first line shown.
func (p *Pane) Offset() int { return p.offset }

// Rows is how many lines show, as of the last Fit.
func (p *Pane) Rows() int { return p.rows }

// Total is the page's length, as of the last Fit.
func (p *Pane) Total() int { return p.total }

// Reveal scrolls the line of the focused item into view when a cursor move asked for it; itemLine is the line of each
// item and focused -1 is none.
func (p *Pane) Reveal(itemLine []int, focused int) {
	if p.follow && focused >= 0 && focused < len(itemLine) {
		line := itemLine[focused]

		switch {
		case line < p.offset:
			p.offset = line
		case line >= p.offset+p.rows:
			p.offset = line - p.rows + 1
		default:
		}
	}

	p.Scroll(0)
	p.follow = false
}

// Visible is the window of lines, each gutter cells in and text cells wide, with the scrollbar column on the right when
// the page overflows.
func (p *Pane) Visible(palette style.Palette, lines []string, text, gutter int) []string {
	bar := style.Scrollbar{Total: p.total, View: p.rows, Offset: p.offset}.Cells(palette, false)
	parts := make([]string, 0, p.rows)

	for i := range p.rows {
		row := ""
		if p.offset+i < len(lines) {
			row = lines[p.offset+i]
		}

		cell := " "
		if bar != nil {
			cell = bar[i]
		}

		parts = append(parts, strings.Repeat(" ", gutter)+style.Scrollbar{}.Append(row, text, cell))
	}

	return parts
}

// Hits names the item rows in view, so a click can tell which it landed on; rowAt holds each line's [ItemID].
func (p *Pane) Hits(rowAt []string) *ListHit {
	from, to := p.offset, min(len(rowAt), p.offset+p.rows)
	if len(rowAt) == 0 || to <= from {
		return nil
	}

	return &ListHit{Top: FrameTop, Rows: slices.Clone(rowAt[from:to]), Selected: -1}
}

// Scroll keeps the selected row inside a window of rows; the zero value starts at the top.
type Scroll struct{ Offset int }

// Follow moves the window the least that shows selected, and returns its offset. selected -1 keeps the window.
func (s *Scroll) Follow(total, selected, height int) int {
	s.Offset = min(max(0, s.Offset), max(0, total-height))

	if selected >= 0 && selected < s.Offset {
		s.Offset = selected
	} else if selected >= s.Offset+height {
		s.Offset = selected - height + 1
	}

	return s.Offset
}
