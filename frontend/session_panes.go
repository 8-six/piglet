package frontend

import (
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/layout"
	"github.com/8-six/pig-crush/frontend/style"
)

type paneKind int

const (
	paneChat paneKind = iota + 1
	paneSidebar
	paneEditor
	paneModal
)

// paneID names a pane across frames; index tells modals apart.
type paneID struct {
	kind  paneKind
	index int
}

// pane is one area of the last frame that mouse input can land on.
type pane struct {
	id   paneID
	area layout.Rect // everything the pane drew
	text layout.Rect // the part that can be selected: no gutter, scrollbar or border
	raw  []string    // the rows as drawn, before any highlight, one per row of area
}

// sidebarGutter is the right edge of the sidebar that holds the scrollbar and the gap.
const sidebarGutter = 2

// selection is the text a drag marked, in screen cells, in one pane.
//
// top is the chat's first list row when the cells were taken: a chat selection moves with its text when the chat
// scrolls, so a wheel turn keeps it.
type selection struct {
	active         bool
	pane           paneID
	anchor, cursor mousePoint
	top            int
}

// cells is the selection in today's screen cells: a chat selection shifts by how far the chat scrolled since, and an
// end that scrolled out of the pane sits on the pane's edge.
func (s *session) cells(p pane) (a, b mousePoint) {
	sel := s.mouse.sel
	if p.id.kind != paneChat {
		return sel.anchor, sel.cursor
	}

	shift := sel.top - s.chat.Top()
	a, b = sel.anchor, sel.cursor
	a.Row, b.Row = a.Row+shift, b.Row+shift

	if a.Row > b.Row || (a.Row == b.Row && a.Col > b.Col) {
		a, b = b, a
	}

	if a.Row < p.text.Y {
		a = mousePoint{Row: p.text.Y, Col: p.text.X}
	}

	if last := p.text.Y + p.text.H - 1; b.Row > last {
		b = mousePoint{Row: last, Col: p.text.X + p.text.W - 1}
	}

	return a, b
}

// fitTail is fit keeping the last rows.
func fitTail(area layout.Rect, lines []string) []string {
	return fit(area, lines[max(0, len(lines)-area.H):])
}

// fit cuts lines to what an area shows: the first rows, each no wider than the area.
func fit(area layout.Rect, lines []string) []string {
	out := make([]string, 0, min(len(lines), area.H))

	for i := 0; i < len(lines) && i < area.H; i++ {
		out = append(out, ansi.Truncate(lines[i], area.W, ""))
	}

	return out
}

// register records p for hit testing and returns its rows with the selection painted.
func (s *session) register(p pane) []string {
	s.mouse.panes = append(s.mouse.panes, p)

	if !s.mouse.sel.active || s.mouse.sel.pane != p.id {
		return p.raw
	}

	a, b := s.cells(p)
	if a.Row > b.Row {
		return p.raw // the selected text scrolled out of view
	}

	spans := mouseSpans(p.text, a, b)
	out := make([]string, len(p.raw))
	copy(out, p.raw)

	for _, span := range spans {
		if i := span.Row - p.area.Y; i >= 0 && i < len(out) {
			out[i] = mouseHighlight(out[i], p.area.X, span, s.highlightText)
		}
	}

	return out
}

// highlightText paints selected text onPrimary on primary.
func (s *session) highlightText(text string) string {
	return s.palette.Fill(style.Primary, style.OnPrimary, text)
}

// paneAt finds the topmost pane under p; while a dialog is open only dialogs can be hit.
func (s *session) paneAt(p mousePoint) (pane, bool) {
	modal := false

	for _, candidate := range s.mouse.panes {
		modal = modal || candidate.id.kind == paneModal
	}

	for _, candidate := range slices.Backward(s.mouse.panes) {
		if modal && candidate.id.kind != paneModal {
			continue
		}

		if mouseInside(candidate.area, p) {
			return candidate, true
		}
	}

	return pane{}, false
}

// blockPane is the pane of dialog block i; a framed block selects inside its border.
func blockPane(i int, block dialog.Block, columns int) pane {
	area := layout.Rect{X: block.X, Y: block.Y, W: min(blockWidth(block), max(0, columns-block.X)), H: len(block.Lines)}
	text := area

	if len(block.Lines) > 0 && strings.HasPrefix(ansi.Strip(block.Lines[0]), style.FrameTopLeft) {
		text = layout.Rect{X: area.X + 1, Y: area.Y + 1, W: max(0, area.W-borderCells), H: max(0, area.H-borderCells)}
	}

	return pane{id: paneID{kind: paneModal, index: i}, area: area, text: text, raw: fit(area, block.Lines)}
}

const borderCells = 2

func blockWidth(block dialog.Block) int {
	most := 0
	for _, line := range block.Lines {
		most = max(most, ansi.StringWidth(line))
	}

	return most
}

// modalPane is the topmost dialog pane, which the wheel scrolls while the pointer is elsewhere.
func (s *session) modalPane() (pane, bool) {
	for _, candidate := range slices.Backward(s.mouse.panes) {
		if candidate.id.kind == paneModal {
			return candidate, true
		}
	}

	return pane{}, false
}
