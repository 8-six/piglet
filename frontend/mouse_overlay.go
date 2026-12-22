package frontend

import (
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/truffle/frontend/editor"
)

// blockAt is the image block under a cell of the editor pane.
func (s *session) blockAt(p pane, at mousePoint) (editor.Block, bool) {
	ed, ok := editorNode(s.dock)
	if p.id.kind != paneEditor || !ok || !s.live.cfg.ImageChips() {
		return editor.Block{}, false
	}

	row := at.Row - p.area.Y - s.editorRow - editor.TextRow(ed.Text)

	return editor.BlockAtCell(ed.Text, ed.Cursor, p.area.W, row, at.Col-p.area.X)
}

// hoverBlockAt sets the hovered block from the pointer and reports a change.
func (s *session) hoverBlockAt(at mousePoint) bool {
	next := 0

	if p, ok := s.paneAt(at); ok {
		if b, found := s.blockAt(p, at); found {
			next = b.From + 1
		}
	}

	if next == s.mouse.hoverBlock {
		return false
	}

	s.mouse.hoverBlock = next

	return true
}

// clickBlock selects the image block under a click as one unit, so backspace, delete or typing act on all of it.
func (s *session) clickBlock(p pane, at mousePoint) bool {
	b, ok := s.blockAt(p, at)
	ed, hasEditor := editorNode(s.dock)

	if !ok || !hasEditor || s.env.Edit == nil {
		return false
	}

	field := editor.FieldAt(ed.Text, b.To, b.From)
	field.Blocks = true
	field.Cursor, field.Anchor = b.RuneTo, b.RuneFrom
	s.applyField(ed.Text, field)

	return true
}

// overlayTarget is a cell of an extension overlay's lines, counted from the first cell of its first line.
type overlayTarget struct {
	node        string
	row, column int
}

// overlayCell is the cell of an extension overlay a press lands on, when pane p is one.
func (s *session) overlayCell(p pane, at mousePoint) (overlayTarget, bool) {
	if p.id.kind != paneModal || s.viewerOpen() || p.id.index >= len(s.mouse.blocks) {
		return overlayTarget{}, false
	}

	node := s.mouse.blocks[p.id.index].Node
	if node == "" || s.env.Click == nil {
		return overlayTarget{}, false
	}

	row := at.Row - p.text.Y
	if source := s.mouse.blocks[p.id.index].Source; row >= 0 && row < len(source) {
		row = source[row]
	}

	return overlayTarget{node: node, row: row, column: at.Col - p.text.X}, true
}

// overlayClick hands a click on an extension's overlay to its component, which acts on the cell as it would on a click
// in a terminal; a click on the border does nothing.
func (s *session) overlayClick(p pane, at mousePoint, count int) bool {
	target, ok := s.overlayCell(p, at)
	if !ok {
		return false
	}

	if mouseInside(p.text, at) {
		s.env.Click(fe.Click{Node: target.node, Row: target.row, Column: target.column, Count: count})
	}

	return true
}

// ownClick takes a click that the model overlay or an image block in the composer owns, and reports whether it did and
// whether the screen changed.
func (s *session) ownClick(p pane, at mousePoint, count int) (handled, changed bool) {
	switch {
	case s.takesClicks():
		return true, s.viewerClick(p, at)
	case s.choose.open && p.id.kind != paneModal:
		return true, s.closeChooser()
	case s.choose.open:
		return true, s.chooserPress(at, count)
	case p.id.kind == paneEditor:
		clicked := s.clickBlock(p, at)

		return clicked, clicked
	default:
		return false, false
	}
}
