package frontend

import (
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/truffle/frontend/layout"
)

// click acts on the clickable thing under a press: a card toggles, a dialog row highlights and, clicked twice, chooses.
func (s *session) click(p pane, at mousePoint, count int) bool {
	if handled, changed := s.ownClick(p, at, count); handled {
		return changed
	}

	if s.pickerClick(p, at, count) {
		return true
	}

	if s.overlayClick(p, at, count) {
		return false
	}

	if p.id.kind == paneChat {
		if id := s.hotName(at, kindCard); id != "" {
			return s.clickCard(id, count)
		}

		return false
	}

	id := s.hotName(at, kindRow)
	if id == "" || p.id.kind != paneModal || s.env.Act == nil {
		return false
	}

	kind := fe.Highlight
	if count > 1 {
		kind = fe.Choose
	}

	s.act(fe.Action{Node: s.mouse.blocks[p.id.index].List.Node, Kind: kind, Item: id})

	return false
}

// selectRun marks the run find picks on the row under at (a word, or the line), which the release copies.
func (s *session) selectRun(p pane, at mousePoint, find func(line string, column int) (from, to int, ok bool)) bool {
	row := at.Row - p.area.Y
	if row < 0 || row >= len(p.raw) {
		return false
	}

	from, to, ok := find(p.raw[row], at.Col-p.area.X)

	from, to = max(from+p.area.X, p.text.X), min(to+p.area.X, p.text.X+p.text.W)
	if !ok || from >= to {
		return false
	}

	s.mouse.sel = selection{
		active: true, pane: p.id, top: s.chat.Top(),
		anchor: mousePoint{Row: at.Row, Col: from}, cursor: mousePoint{Row: at.Row, Col: to - 1},
	}
	s.mouse.copyOnLift = true

	return true
}

func (s *session) drag(at mousePoint) bool {
	held := s.mouse.held
	if held == nil {
		return false
	}

	p, ok := s.paneByID(held.pane)
	if !ok {
		return false
	}

	s.mouse.clicks.Reset()

	if p.id.kind == paneChat {
		s.chat.Scroll(edgeScroll(p.text, at))
		s.chat.Render(p.area.W, p.area.H) // the new top, before the cursor is taken in its frame
	}

	cursor := mouseClamp(p.text, at)
	if p.id.kind == paneChat {
		cursor.Row -= held.top - s.chat.Top() // into the press's frame
	}

	if cursor == s.mouse.sel.cursor && s.mouse.sel.active {
		return false
	}

	s.mouse.sel = selection{active: true, pane: held.pane, anchor: held.anchor, cursor: cursor, top: held.top}
	s.mouse.copyOnLift = true

	return true
}

// edgeScroll is how far a drag scrolls the chat: one row toward the edge the pointer went past, none inside.
func edgeScroll(text layout.Rect, at mousePoint) int {
	switch {
	case at.Row < text.Y:
		return -1
	case at.Row >= text.Y+text.H:
		return 1
	default:
		return 0
	}
}

func (s *session) release() bool {
	s.mouse.held = nil

	if !s.mouse.copyOnLift || !s.mouse.sel.active {
		return false
	}

	s.mouse.copyOnLift = false

	p, ok := s.paneByID(s.mouse.sel.pane)
	if !ok {
		return false
	}

	a, b := s.cells(p)
	if a.Row > b.Row {
		return false
	}

	text := mouseText(p.raw, p.area, mouseSpans(p.text, a, b))
	if text == "" {
		return false
	}

	copyText(s.env.Out, text)

	return true
}

func (s *session) paneByID(id paneID) (pane, bool) {
	for _, p := range s.mouse.panes {
		if p.id == id {
			return p, true
		}
	}

	return pane{}, false
}

// spaceExpands reports whether a space should toggle the focused card: only while the editor is empty, so typing is
// never taken.
func (s *session) spaceExpands(input string) bool {
	if input != " " || s.mouse.focusedCard == "" {
		return false
	}

	ed, ok := editorNode(s.dock)

	return ok && ed.Text == ""
}

// clickCard toggles the card under a press and makes it the card space toggles.
func (s *session) clickCard(id string, count int) bool {
	// Only the first press of a double or triple click toggles, so a quick second click never undoes it.
	if count != 1 {
		return false
	}

	s.chat.Toggle(id)
	s.mouse.focusedCard = id

	return true
}
