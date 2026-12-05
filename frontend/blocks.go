package frontend

import (
	"github.com/8-six/pig-crush/frontend/editor"
	"github.com/8-six/pig-crush/frontend/mouse"
)

// blockAt is the image block under a cell of the editor pane.
func (s *session) blockAt(p pane, at mouse.Point) (editor.Block, bool) {
	ed, ok := editorNode(s.dock)
	if p.id.kind != paneEditor || !ok || !s.live.cfg.ImageChips() {
		return editor.Block{}, false
	}

	row := at.Row - p.area.Y - s.editorRow - editor.TextRow(ed.Text)

	return editor.BlockAtCell(ed.Text, ed.Cursor, p.area.W, row, at.Col-p.area.X-editor.PromptWidth)
}

// hoverBlockAt sets the hovered block from the pointer and reports a change.
func (s *session) hoverBlockAt(at mouse.Point) bool {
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
func (s *session) clickBlock(p pane, at mouse.Point) bool {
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
