package frontend

import (
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

// wheelTurn gathers a wheel notch at a cell; the first notch of a window schedules flushWheel, so a fast wheel scrolls
// once per window instead of once per report.
func (s *session) wheelTurn(delta int, at mousePoint) {
	if delta == 0 {
		return
	}

	s.mouse.wheelAt = at

	if s.mouse.wheel.Add(delta) {
		time.AfterFunc(wheelWindow, s.flushWheel)
	}
}

// flushWheel applies the turns gathered in the last window to the pane the pointer was over.
func (s *session) flushWheel() {
	s.mu.Lock()
	defer s.mu.Unlock()

	delta := s.mouse.wheel.Take()
	if s.closed || delta == 0 {
		return
	}

	p, ok := s.paneAt(s.mouse.wheelAt)
	if !ok {
		p, ok = s.modalPane() // a dialog takes the wheel wherever the pointer is
	}

	if !ok {
		return
	}

	switch p.id.kind {
	case paneChat:
		s.chat.Scroll(delta * wheelLines)
	case paneModal:
		s.modalWheel(p, delta)
	case paneEditor:
		return
	default:
	}

	_ = s.paint() // a failed repaint is retried by the next one
}

// modalWheel scrolls the dialog under the pointer by delta notches.
func (s *session) modalWheel(p pane, delta int) {
	if s.choose.open {
		for range max(delta, -delta) * wheelLines {
			before := s.choose.selected

			s.chooserMove(chooserWheelCommand(delta), len(s.entries()))

			if (delta > 0) != (s.choose.selected > before) && s.choose.selected != before { // the wheel stops at the ends
				s.choose.selected = before

				break
			}
		}

		return
	}

	if s.overlayWheel(p, delta) {
		return
	}

	if s.viewerOpen() {
		s.mouse.clearSelection()
		s.scroller().Scroll(delta * wheelLines)

		return
	}

	s.moveHighlight(p.id.index, delta*wheelLines)
}

// overlayWheel hands a wheel turn to the extension overlay under the pointer, or the topmost one when the pointer is
// elsewhere; it reports whether an overlay took it.
func (s *session) overlayWheel(p pane, delta int) bool {
	if p.id.index >= len(s.mouse.blocks) || s.mouse.blocks[p.id.index].Node == "" || s.env.Wheel == nil {
		return false
	}

	row := min(max(s.mouse.wheelAt.Row, p.text.Y), p.text.Y+max(p.text.H-1, 0)) - p.text.Y
	column := min(max(s.mouse.wheelAt.Col, p.text.X), p.text.X+max(p.text.W-1, 0)) - p.text.X

	s.env.Wheel(fe.Wheel{Node: s.mouse.blocks[p.id.index].Node, Row: row, Column: column, Delta: delta})

	return true
}

// moveHighlight steps a dialog's highlighted row by delta, as the arrow keys would.
func (s *session) moveHighlight(index, delta int) {
	list := s.mouse.blocks[index].List
	if list != nil && list.Node == "" {
		s.settingsWheel(delta)

		return
	}

	if list == nil || len(list.Items) == 0 || s.env.Act == nil {
		return
	}

	target := min(max(max(list.Selected, 0)+delta, 0), len(list.Items)-1)
	if target == list.Selected {
		return
	}

	list.Selected = target
	s.act(fe.Action{Node: list.Node, Kind: fe.Highlight, Item: list.Items[target]})
}
