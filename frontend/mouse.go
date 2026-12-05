package frontend

import (
	"time"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/mouse"
)

const (
	enableMouse  = "\x1b[?1000h\x1b[?1003h\x1b[?1006h"
	disableMouse = "\x1b[?1006l\x1b[?1003l\x1b[?1000l"

	wheelWindow = 16 * time.Millisecond // wheel turns closer than this move the view once
	wheelLines  = 3                     // rows one notch scrolls in the chat and the sidebar
	doubleClick = 2
)

// press is a left button held down inside a pane's selectable area.
type press struct {
	pane   paneID
	anchor mouse.Point
}

// mouseState is everything the pointer touches; the session's lock guards it.
type mouseState struct {
	panes  []pane         // of the last frame
	blocks []dialog.Block // the dialogs of the last frame
	sel    selection

	held        *press
	copyOnLift  bool // a drag or multi-click marked text that the release copies
	clicks      mouse.Clicks
	wheel       mouse.Coalescer
	wheelAt     mouse.Point
	toast       string
	toastLevel  fe.ToastLevel
	seenToasts  map[string]bool // transcript toasts already shown
	toastSeq    int
	focusedCard string // the card last clicked: space toggles it while the editor is empty
}

func (m *mouseState) clearSelection() bool {
	was := m.sel.active
	m.sel, m.held, m.copyOnLift = selection{}, nil, false

	return was
}

// handleMouse takes every report in input; none of them ever reaches PiG's editor.
func (s *session) handleMouse(events []mouse.Event) {
	changed := false

	for _, event := range events {
		if s.mouseEvent(event) {
			changed = true
		}
	}

	if changed {
		_ = s.paint()
	}
}

func (s *session) mouseEvent(event mouse.Event) bool {
	at := mouse.Point{Row: event.Y, Col: event.X}

	switch {
	case event.Kind == mouse.Move:
		return s.hover(at)
	case event.Kind == mouse.Wheel:
		s.wheelTurn(event.Delta, at)

		return false
	case event.Button != mouse.Left:
		return false
	case event.Kind == mouse.Press:
		return s.press(at)
	case event.Kind == mouse.Drag:
		return s.drag(at)
	case event.Kind == mouse.Release:
		return s.release()
	default:
		return false
	}
}

// itemAt is what a click on a cell would act on: the card in the chat, the dialog row in a dialog.
func (s *session) itemAt(p pane, at mouse.Point) string {
	if p.id.kind == paneChat {
		id, _ := s.chat.Target(at.Row - p.area.Y)

		return id
	}

	if p.id.kind != paneModal {
		return ""
	}

	block := s.mouse.blocks[p.id.index]
	if block.List == nil {
		return ""
	}

	row := at.Row - block.Y - block.List.Top
	if row < 0 || row >= len(block.List.Rows) {
		return ""
	}

	return block.List.Rows[row]
}

// sidebarTarget is the skill name or the section title a click on the sidebar cell would act on.
func (s *session) sidebarTarget(p pane, at mouse.Point) (skill, section string) {
	row := at.Row - p.area.Y

	if found, ok := s.bar.SkillAt(row); ok {
		return found.Name, ""
	}

	title, _ := s.bar.SectionAt(row)

	return "", title
}

func (s *session) hover(at mouse.Point) bool {
	var card, item, skill, section string

	if p, ok := s.paneAt(at); ok {
		switch p.id.kind { //nolint:exhaustive // editor and dialogs share the item lookup
		case paneSidebar:
			skill, section = s.sidebarTarget(p, at)
		case paneChat:
			card = s.itemAt(p, at)
		default:
			item = s.itemAt(p, at)
		}
	}

	changed := s.chat.SetHover(card)
	if skill != s.hoverSkill || section != s.hoverSection {
		s.hoverSkill, s.hoverSection, changed = skill, section, true
	}

	return s.modal.SetHover(item) || changed
}

func (s *session) press(at mouse.Point) bool {
	changed := s.mouse.clearSelection()
	count := s.mouse.clicks.Press(time.Now(), at.Col, at.Row)

	p, ok := s.paneAt(at)
	if !ok {
		return s.closeSkill() || changed
	}

	changed = s.click(p, at, count) || changed

	if s.skillOpen {
		return true
	}

	if !mouse.Inside(p.text, at) {
		return changed
	}

	switch count {
	case 1:
		s.mouse.held = &press{pane: p.id, anchor: at}
	case doubleClick:
		return s.selectRun(p, at, mouse.WordAt) || changed
	default:
		return s.selectRun(p, at, lineAround) || changed
	}

	return changed
}

// lineAround is mouse.LineAt for a pointer anywhere on the row.
func lineAround(line string, _ int) (from, to int, ok bool) {
	return mouse.LineAt(line)
}

// click acts on the clickable thing under a press: a card toggles, a dialog row highlights and, clicked twice, chooses.
func (s *session) click(p pane, at mouse.Point, count int) bool {
	if p.id.kind == paneSidebar {
		if title, ok := s.bar.SectionAt(at.Row - p.area.Y); ok && count == 1 {
			s.bar.Toggle(title)

			return true
		}

		skill, ok := s.bar.SkillAt(at.Row - p.area.Y)
		if !ok {
			return false
		}

		s.openSkill(skill)

		return true
	}

	id := s.itemAt(p, at)
	if id == "" {
		return false
	}

	if p.id.kind == paneChat {
		return s.clickCard(id, count)
	}

	kind := fe.Highlight
	if count > 1 {
		kind = fe.Choose
	}

	if p.id.kind == paneModal && s.env.Act != nil {
		s.env.Act(fe.Action{Node: s.mouse.blocks[p.id.index].List.Node, Kind: kind, Item: id})
	}

	return false
}

// selectRun marks the run find picks on the row under at (a word, or the line), which the release copies.
func (s *session) selectRun(p pane, at mouse.Point, find func(line string, column int) (from, to int, ok bool)) bool {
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
		active: true, pane: p.id,
		anchor: mouse.Point{Row: at.Row, Col: from}, cursor: mouse.Point{Row: at.Row, Col: to - 1},
	}
	s.mouse.copyOnLift = true

	return true
}

func (s *session) drag(at mouse.Point) bool {
	held := s.mouse.held
	if held == nil {
		return false
	}

	p, ok := s.paneByID(held.pane)
	if !ok {
		return false
	}

	s.mouse.clicks.Reset()

	cursor := mouse.Clamp(p.text, at)
	if cursor == s.mouse.sel.cursor && s.mouse.sel.active {
		return false
	}

	s.mouse.sel = selection{active: true, pane: held.pane, anchor: held.anchor, cursor: cursor}
	s.mouse.copyOnLift = true

	return true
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

	text := mouse.Text(p.raw, p.area, mouse.Spans(p.text, s.mouse.sel.anchor, s.mouse.sel.cursor))
	if text == "" {
		return false
	}

	copyText(s.env.Out, text)
	s.showToast(copiedMessage)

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

func (s *session) showToast(text string) {
	s.showLevelToast(text, fe.ToastInfo)
}

// showLevelToast puts text over the help row for toastLife with the badge of its level.
func (s *session) showLevelToast(text string, level fe.ToastLevel) {
	s.mouse.toast = text
	s.mouse.toastLevel = level
	s.mouse.toastSeq++
	seq := s.mouse.toastSeq

	time.AfterFunc(s.live.cfg.ToastLife(), func() {
		s.mu.Lock()
		defer s.mu.Unlock()

		if s.closed || s.mouse.toastSeq != seq {
			return
		}

		s.mouse.toast = ""
		_ = s.paint()
	})
}

func (s *session) wheelTurn(delta int, at mouse.Point) {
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
		return
	}

	switch p.id.kind {
	case paneChat:
		s.mouse.clearSelection()
		s.chat.Scroll(delta * wheelLines)
	case paneSidebar:
		s.mouse.clearSelection()
		s.bar.Scroll(delta*wheelLines, time.Now())
	case paneModal:
		if s.skillOpen {
			s.mouse.clearSelection()
			s.skill.Scroll(delta * wheelLines)
		} else {
			s.moveHighlight(p.id.index, delta)
		}
	case paneEditor:
		return
	default:
	}

	_ = s.paint()
}

// moveHighlight steps a dialog's highlighted row by delta, as the arrow keys would.
func (s *session) moveHighlight(index, delta int) {
	list := s.mouse.blocks[index].List
	if list == nil || len(list.Items) == 0 || s.env.Act == nil {
		return
	}

	target := min(max(max(list.Selected, 0)+delta, 0), len(list.Items)-1)
	if target == list.Selected {
		return
	}

	list.Selected = target
	s.env.Act(fe.Action{Node: list.Node, Kind: fe.Highlight, Item: list.Items[target]})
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

// clickCard toggles the card under a press; a double click undoes the second toggle's confusion by toggling only the
// card the first click already acted on.
func (s *session) clickCard(id string, count int) bool {
	switch {
	case count == 1:
		s.chat.Toggle(id)
		s.mouse.focusedCard = id

		return true
	case count == doubleClick && id == s.mouse.focusedCard:
		s.chat.Toggle(id) // the first click of a double click already toggled it

		return true
	default:
		return false
	}
}
