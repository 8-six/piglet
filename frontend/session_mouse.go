package frontend

import (
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/layout"
	"github.com/8-six/pig-crush/frontend/modelpicker"
	"github.com/8-six/pig-crush/frontend/sidebar"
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
	anchor mousePoint
	top    int // the chat's first list row at the press, the frame anchor is in
}

// mouseState is everything the pointer touches; the session's lock guards it.
type mouseState struct {
	panes  []pane         // of the last frame
	blocks []dialog.Block // the dialogs of the last frame
	sel    selection

	held        *press
	copyOnLift  bool // a drag or multi-click marked text that the release copies
	clicks      mouseClicks
	wheel       mouseCoalescer
	wheelAt     mousePoint
	toast       string
	toastLevel  fe.ToastLevel
	seenToasts  map[string]bool // transcript toasts already shown
	toastSeq    int
	toastTimer  *time.Timer // the clock of the toast showing
	focusedCard string      // the card last clicked: space toggles it while the editor is empty
	hoverBlock  int         // 1 + the UTF-16 start of the hovered image block; 0 for none
}

func (m *mouseState) clearSelection() bool {
	was := m.sel.active
	m.sel, m.held, m.copyOnLift = selection{}, nil, false

	return was
}

// handleMouse takes every report in input; none of them ever reaches PiG's editor.
func (s *session) handleMouse(events []mouseEvent) {
	changed := false

	for _, event := range events {
		if s.mouseEvent(event) {
			changed = true
		}
	}

	if changed {
		_ = s.paint() // a failed repaint is retried by the next one
	}
}

func (s *session) mouseEvent(event mouseEvent) bool {
	at := mousePoint{Row: event.Y, Col: event.X}

	switch {
	case event.Kind == mouseMove:
		return s.hover(at)
	case event.Kind == mouseWheel:
		s.wheelTurn(event.Delta, at)

		return false
	case event.Button != mouseLeft:
		return false
	case event.Kind == mousePress:
		return s.press(at)
	case event.Kind == mouseDrag:
		return s.drag(at)
	case event.Kind == mouseRelease:
		return s.release()
	default:
		return false
	}
}

// The kinds of hot target the frontend registers; see hotID.
const (
	kindCard    = "card"    // a chat entry
	kindSkill   = "skill"   // a sidebar skill row
	kindSection = "section" // a sidebar section header
	kindRow     = "row"     // a dialog row
	kindTab     = "tab"     // a dialog tab label
	kindQuota   = "quota"   // the sidebar's plan usage rows, or the help row's quota chip
	kindContext = "context" // the help row's context chip

	kindCheckpoints = "checkpoints" // the sidebar's checkpoint rows
	kindAgents      = "agents"      // the sidebar's agents rows
)

// hotName is the name of the target under a cell when it is of the kind, "" otherwise.
func (s *session) hotName(at mousePoint, kind string) string {
	if got, name := hotSplit(s.hot.At(at.Row, at.Col)); got == kind {
		return name
	}

	return ""
}

// hover moves the pointer over what lies under at; every hovered thing is a hot target, drawn lit on the next frame.
func (s *session) hover(at mousePoint) bool {
	blockChanged := s.hoverBlockAt(at)

	return s.hot.SetHover(s.hot.At(at.Row, at.Col)) || blockChanged
}

// clearHover forgets what the pointer was over, for when the screen under it changed.
func (s *session) clearHover() {
	s.hot.SetHover("")
	s.mouse.hoverBlock = 0
}

// opener is what a click on the hot target opens: the Quota, Checkpoints or Context overlay; nil for any other target.
func (s *session) opener(id string) func() {
	switch id {
	case hotID(kindQuota, quotaTarget):
		return s.openQuota
	case hotID(kindCheckpoints, checkpointsTarget):
		return s.openCheckpoints
	case hotID(kindAgents, agentsTarget):
		return s.openAgents
	case hotID(kindContext, contextTarget):
		return s.openContext
	default:
		return nil
	}
}

// hotClick acts on a click on a clickable run of the help row or the sidebar: the model or the thinking level opens its
// overlay, and the chips and rows open theirs (see opener).
func (s *session) hotClick(at mousePoint) bool {
	id := s.hot.At(at.Row, at.Col)

	if open := s.opener(id); open != nil && !s.viewerOpen() && !s.choose.open {
		s.sidebarFocused = false

		open()

		return true
	}

	if (id != modelpicker.PickModel && id != modelpicker.PickThinking) || s.viewerOpen() || s.choose.open {
		return false
	}

	s.openChooser(id)

	return true
}

func (s *session) press(at mousePoint) bool {
	changed := s.mouse.clearSelection()
	count := s.mouse.clicks.Press(time.Now(), at.Col, at.Row)

	if s.hotClick(at) {
		return true
	}

	p, ok := s.paneAt(at)
	if !ok {
		if s.closeViewerAndOverlay() {
			return true
		}

		return s.closeChooser() || changed
	}

	s.blurSidebarOutside(p)

	// A header only toggles its section: no drag, and no word or line selection on a double or triple click.
	if s.onHeader(p, at) {
		return s.click(p, at, count) || changed
	}

	changed = s.click(p, at, count) || changed
	if s.viewerOpen() {
		return true
	}

	// The extension's component owns a click on its overlay: no text selection over it.
	if _, forwarded := s.overlayCell(p, at); forwarded || !mouseInside(p.text, at) {
		return changed
	}

	return s.startSelection(p, at, count) || changed
}

// startSelection begins a drag on a single click, and selects a word on a double click or a line on a triple one.
func (s *session) startSelection(p pane, at mousePoint, count int) bool {
	switch count {
	case 1:
		s.mouse.held = &press{pane: p.id, anchor: at, top: s.chat.Top()}

		return false
	case doubleClick:
		return s.selectRun(p, at, mouseWordAt)
	default:
		return s.selectRun(p, at, lineAround)
	}
}

// lineAround is mouseLineAt for a pointer anywhere on the row.
func lineAround(line string, _ int) (from, to int, ok bool) {
	return mouseLineAt(line)
}

// click acts on the clickable thing under a press: a card toggles, a dialog row highlights and, clicked twice, chooses.
func (s *session) click(p pane, at mousePoint, count int) bool {
	if handled, changed := s.ownClick(p, at, count); handled {
		return changed
	}

	if s.pickerClick(p, at, count) {
		return true
	}

	if p.id.kind == paneSidebar {
		return s.sidebarClick(at, count)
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

// sidebarClick acts on a click in the sidebar: a section header folds and a skill opens its viewer.
func (s *session) sidebarClick(at mousePoint, count int) bool {
	kind, name := hotSplit(s.hot.At(at.Row, at.Col))

	switch kind {
	case kindSection:
		if count != 1 {
			return false
		}

		if name == sidebar.TitleContext {
			s.sidebarFocused = false
			s.openContext()

			return true
		}

		s.bar.Toggle(name)

		return true
	case kindSkill:
		skill, ok := s.bar.SkillNamed(name)
		if !ok {
			return false
		}

		s.sidebarFocused = false
		s.openSkill(skill)

		return true
	default:
		return false
	}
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

// onHeader reports whether the press is on a sidebar section header.
func (s *session) onHeader(p pane, at mousePoint) bool {
	return p.id.kind == paneSidebar && s.hotName(at, kindSection) != ""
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

	return overlayTarget{node: node, row: at.Row - p.text.Y, column: at.Col - p.text.X}, true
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
