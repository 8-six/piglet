package frontend

import (
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/modelpicker"
)

const (
	enableMouse  = "\x1b[?1000h\x1b[?1003h\x1b[?1006h"
	disableMouse = "\x1b[?1006l\x1b[?1003l\x1b[?1000l"

	wheelWindow = 16 * time.Millisecond // wheel turns closer than this move the view once
	wheelLines  = 3                     // rows one notch scrolls in the chat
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
	seenToasts  map[string]string // the text of each transcript notice already shown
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
	kindCard       = "card"       // a chat entry
	kindRow        = "row"        // a dialog row
	kindTab        = "tab"        // a dialog tab label
	kindHint       = "hint"       // a key of a dialog's footer
	kindCompletion = "completion" // an item of the completion list
	kindContext    = "context"    // the box's context chip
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

// opener is what a click on the hot target opens: the Quota, Agents or Context overlay; nil for any other target.
func (s *session) opener(id string) func() {
	switch id {
	case hotID(kindContext, contextTarget):
		return s.openContext
	default:
		if kind, name := hotSplit(id); kind == kindWork {
			return func() { s.workClick(name) }
		}

		return nil
	}
}

// hotClick opens a picker or overlay for a clickable run of the box's border or the chat.
func (s *session) hotClick(at mousePoint) bool {
	id := s.hot.At(at.Row, at.Col)

	if s.completionClick(at) || s.hintClick(at) {
		return true
	}

	if open := s.opener(id); open != nil && !s.viewerOpen() && !s.choose.open {
		open()

		return true
	}

	if (id != modelpicker.PickModel && id != modelpicker.PickThinking && id != modePick) ||
		s.viewerOpen() || s.choose.open {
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
		return s.pressOutside() || changed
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
