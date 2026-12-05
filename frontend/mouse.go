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
	hoverBlock  int    // 1 + the UTF-16 start of the hovered image block; 0 for none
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

	title, _ := s.bar.SectionAt(row, at.Col-p.area.X)

	return "", title
}

func (s *session) hover(at mouse.Point) bool {
	var card, item, skill, section, pick string

	blockChanged := s.hoverBlockAt(at)

	if p, ok := s.paneAt(at); ok {
		switch p.id.kind { //nolint:exhaustive // editor and dialogs share the item lookup
		case paneSidebar:
			skill, section = s.sidebarTarget(p, at)
			pick = s.bar.PickAt(at.Row - p.area.Y)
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

	if pick != s.hoverPick {
		s.hoverPick, changed = pick, true
	}

	return s.modal.SetHover(item) || changed || blockChanged
}

func (s *session) press(at mouse.Point) bool {
	changed := s.mouse.clearSelection()
	count := s.mouse.clicks.Press(time.Now(), at.Col, at.Row)

	p, ok := s.paneAt(at)
	if !ok {
		return s.closeSkill() || s.closeChooser() || changed
	}

	// A header only toggles its section: no drag, and no word or line selection on a double or triple click.
	if s.onHeader(p, at) {
		return s.click(p, at, count) || changed
	}

	changed = s.click(p, at, count) || changed
	if s.skillOpen {
		return true
	}

	// The extension's component owns a click on its overlay: no text selection over it.
	if _, forwarded := s.overlayCell(p, at); forwarded || !mouse.Inside(p.text, at) {
		return changed
	}

	return s.startSelection(p, at, count) || changed
}

// startSelection begins a drag on a single click, and selects a word on a double click or a line on a triple one.
func (s *session) startSelection(p pane, at mouse.Point, count int) bool {
	switch count {
	case 1:
		s.mouse.held = &press{pane: p.id, anchor: at}

		return false
	case doubleClick:
		return s.selectRun(p, at, mouse.WordAt)
	default:
		return s.selectRun(p, at, lineAround)
	}
}

// lineAround is mouse.LineAt for a pointer anywhere on the row.
func lineAround(line string, _ int) (from, to int, ok bool) {
	return mouse.LineAt(line)
}

// click acts on the clickable thing under a press: a card toggles, a dialog row highlights and, clicked twice, chooses.
func (s *session) click(p pane, at mouse.Point, count int) bool {
	if handled, changed := s.ownClick(p, at, count); handled {
		return changed
	}

	if s.pickerClick(p, at, count) {
		return true
	}

	if p.id.kind == paneSidebar {
		return s.sidebarClick(p, at, count)
	}

	if s.overlayClick(p, at, count) {
		return false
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
		s.act(fe.Action{Node: s.mouse.blocks[p.id.index].List.Node, Kind: kind, Item: id})
	}

	return false
}

// sidebarClick acts on a click in the sidebar: a section header folds, the model or reasoning row opens the overlay and
// a skill opens its viewer.
func (s *session) sidebarClick(p pane, at mouse.Point, count int) bool {
	if title, ok := s.bar.SectionAt(at.Row-p.area.Y, at.Col-p.area.X); ok && count == 1 {
		s.bar.Toggle(title)

		return true
	}

	if pick := s.bar.PickAt(at.Row - p.area.Y); pick != "" && count == 1 {
		s.openChooser(pick)

		return true
	}

	skill, ok := s.bar.SkillAt(at.Row - p.area.Y)
	if !ok {
		return false
	}

	s.openSkill(skill)

	return true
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
		p, ok = s.modalPane() // a dialog takes the wheel wherever the pointer is
	}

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
		s.modalWheel(p, delta)
	case paneEditor:
		return
	default:
	}

	_ = s.paint()
}

// modalWheel scrolls the dialog under the pointer by delta notches.
func (s *session) modalWheel(p pane, delta int) {
	if s.choose.open {
		for range max(delta, -delta) * wheelLines {
			s.chooserMove(chooserWheelCommand(delta), len(s.entries()))
		}

		return
	}

	if s.overlayWheel(p, delta) {
		return
	}

	if s.skillOpen {
		s.mouse.clearSelection()
		s.skill.Scroll(delta * wheelLines)
	} else {
		s.moveHighlight(p.id.index, delta*wheelLines)
	}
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

// onHeader reports whether the press is on a sidebar section header.
func (s *session) onHeader(p pane, at mouse.Point) bool {
	if p.id.kind != paneSidebar {
		return false
	}

	_, found := s.bar.SectionAt(at.Row-p.area.Y, at.Col-p.area.X)

	return found
}

// overlayTarget is a cell of an extension overlay's lines, counted from the first cell of its first line.
type overlayTarget struct {
	node        string
	row, column int
}

// overlayCell is the cell of an extension overlay a press lands on, when pane p is one.
func (s *session) overlayCell(p pane, at mouse.Point) (overlayTarget, bool) {
	if p.id.kind != paneModal || s.skillOpen || p.id.index >= len(s.mouse.blocks) {
		return overlayTarget{}, false
	}

	node := s.mouse.blocks[p.id.index].Node
	if node == "" || s.env.Click == nil {
		return overlayTarget{}, false
	}

	return overlayTarget{node: node, row: at.Row - p.text.Y, column: at.Col - p.text.X}, true
}

// overlayClick hands a click on an extension's overlay to its component, which acts on the cell as it would on a click
// in a terminal; a click on the border does nothing.
func (s *session) overlayClick(p pane, at mouse.Point, count int) bool {
	target, ok := s.overlayCell(p, at)
	if !ok {
		return false
	}

	if mouse.Inside(p.text, at) {
		s.env.Click(fe.Click{Node: target.node, Row: target.row, Column: target.column, Count: count})
	}

	return true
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
