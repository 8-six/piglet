package frontend

import (
	"slices"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/editor"
)

// blockAt is the image block under a cell of the editor pane.
func (s *session) blockAt(p pane, at mousePoint) (editor.Block, bool) {
	ed, ok := editorNode(s.dock)
	if p.id.kind != paneEditor || !ok || !s.live.cfg.ImageChips() {
		return editor.Block{}, false
	}

	row := at.Row - p.area.Y - s.editorRow

	return editor.BlockAtCell(ed.Text, ed.Cursor, p.area.W, s.maxTextRows(), row, at.Col-p.area.X)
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

// overlayClick forwards a click to the extension component.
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

// pressOutside closes the overlay a press landed beside, unless a field of it holds typed text.
func (s *session) pressOutside() bool {
	if s.typedInOverlay() {
		return false
	}

	if s.closeViewerAndOverlay() || s.closeChooser() {
		return true
	}

	if s.clickBeside() {
		return true
	}

	id, node, ok := s.pickerNode()
	if n, isSelector := node.(fe.Selector); !ok || s.env.Act == nil || isSelector && dialog.IsPermission(n) {
		return false
	}

	s.act(fe.Action{Node: id, Kind: fe.Dismiss})

	return true
}

// clickBeside tells a floating extension overlay of a press beside it, as a click on its title, which the border shows
// and no other click reaches. The extension decides whether to close.
func (s *session) clickBeside() bool {
	if _, docked := s.dockedOverlay(); docked || s.env.Click == nil {
		return false
	}

	for _, e := range slices.Backward(s.overlay) {
		if o, ok := e.node.(fe.Overlay); ok && !o.NonCapturing {
			s.env.Click(fe.Click{Node: e.id, Row: 0, Column: 0, Count: 1})

			return true
		}
	}

	return false
}

// typedInOverlay reports whether the open overlay has a field with text in it.
func (s *session) typedInOverlay() bool {
	switch {
	case s.viewer == viewerSessions && s.sessions.rename != nil:
		return true // it opens with the session's name
	case s.viewer == viewerSessions:
		return s.sessions.filter.String() != ""
	case s.viewerOpen():
		return false
	case s.choose.open:
		return s.choose.filter.String() != ""
	default:
		return s.picker.filter.String() != "" || s.picker.set.edit != nil
	}
}

// ownClick handles clicks on the model overlay or an image block.
func (s *session) ownClick(p pane, at mousePoint, count int) (handled, changed bool) {
	switch {
	case s.takesClicks():
		return true, s.viewerClick(p, at)
	case s.choose.open:
		return true, s.chooserPress(at, count)
	case p.id.kind == paneEditor:
		clicked := s.clickBlock(p, at)

		return clicked, clicked
	default:
		return false, false
	}
}
