package frontend

// The permission question replaces the composer, so the chat stays in view.

import (
	"slices"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/keys"
	"github.com/8-six/piglin/frontend/layout"
	"github.com/8-six/piglin/frontend/style"
)

// waitingEntry is the dock's permission selector, when the box layout draws it in the composer's place.
func (s *session) waitingEntry() (string, fe.Selector, bool) {
	for _, e := range s.dock {
		if n, ok := e.node.(fe.Selector); ok && dialog.IsPermission(n) && !s.drawsNative(e.id) {
			return e.id, n, true
		}
	}

	return "", fe.Selector{}, false
}

// reasonLines is the dock's text while PiG asks why a call is denied: the tool and what is typed so far.
func (s *session) reasonLines() (tool, text string, ok bool) {
	for _, e := range s.dock {
		switch n := e.node.(type) {
		case fe.Editor, fe.Selector, fe.Settings:
			return "", "", false
		case fe.Lines:
			if tool, text, ok := dialog.ReasonField(n.Lines); ok {
				return tool, text, true
			}
		default:
		}
	}

	return "", "", false
}

// waiting is the question the box shows in the composer's place, drawn width cells wide inside the box's sides.
func (s *session) waiting(width int) (dialog.Waiting, bool) {
	if id, n, ok := s.waitingEntry(); ok {
		s.settle(id, n)

		if ask, ok := dialog.ParseAsk(n); ok {
			s.lastAsk = ask
		}

		if s.askNode != id {
			s.askNode, s.askBody = id, dialog.Body{}
		}

		w := dialog.PermissionPrompt(s.palette, id, n, s.askView(width))
		s.askBody = w.Body

		return w, true
	}

	if tool, text, ok := s.reasonLines(); ok {
		ask := s.lastAsk
		if ask.Tool != tool {
			ask = dialog.Ask{Tool: tool}
		}

		n := len([]rune(text))

		return dialog.ReasonPrompt(s.palette, ask, dialog.Input{Text: text, Cursor: n, Anchor: n}, s.askView(width)), true
	}

	return dialog.Waiting{}, false
}

// askChrome is the rows around a question's own: the top row, the gap and the borders.
const askChrome = 4

// askPad is the blank rows above and below the question's rows: none on a short terminal, where the call needs them.
func (s *session) askPad() int {
	if s.rows < fullRows {
		return 0
	}

	return 1
}

// askView is the room a question has, and how far its call is scrolled.
func (s *session) askView(width int) dialog.View {
	rows := s.rows - askChrome - s.askPad()*2 //nolint:mnd // above and below

	return dialog.View{Width: width, Rows: rows, Top: s.askBody.Top, Hover: s.modal.Hover}
}

// scrollAsk scrolls the call in the question by delta rows and reports whether it has more rows than fit.
func (s *session) scrollAsk(delta int) bool {
	if s.askBody.Last == 0 {
		return false
	}

	s.askBody.Top = min(max(0, s.askBody.Top+delta), s.askBody.Last)

	return true
}

// askKey scrolls the call on pgup and pgdn.
func (s *session) askKey(n fe.Selector, key keys.Key) bool {
	if !dialog.IsPermission(n) {
		return false
	}

	page := max(1, s.askBody.Page-1) // a row stays in view

	switch key.Name { //nolint:exhaustive // the other keys choose
	case keys.PageUp:
		return s.scrollAsk(-page)
	case keys.PageDown:
		return s.scrollAsk(page)
	default:
		return false
	}
}

// waitingNow reports whether a question waits in the composer's place.
func (s *session) waitingNow() bool {
	if _, _, ok := s.waitingEntry(); ok {
		return true
	}

	_, _, ok := s.reasonLines()

	return ok
}

// waitingBlock draws the question with its title and keys on the top border.
func (s *session) waitingBlock(w dialog.Waiting, width int) dialog.Block {
	p := s.palette
	foot := s.currentFooter()
	edge := p.Fg(style.Separator, style.BorderThin)
	inner := max(0, width-waitingFrame) // the text column, inside "│  " and "  │" as on the work pages
	row := func(text string) string {
		return edge + "  " + dialog.PadTo(ansi.Truncate(text, inner, ""), inner) + "  " + edge
	}

	lines := make([]string, 0, len(w.Rows)+4) //nolint:mnd // the borders and the blank rows
	lines = append(lines, s.boxHeading(foot, width, p.Bold(style.Primary, w.Title)))
	pad := slices.Repeat([]string{row("")}, s.askPad())
	lines = append(lines, pad...)

	for _, text := range w.Rows {
		lines = append(lines, row(text))
	}

	lines = append(lines, pad...)
	lines = append(lines, s.boxControls(foot, layout.Rect{W: width}, false))

	block := dialog.Block{Lines: lines, Docked: true}

	if w.List != nil {
		hit := *w.List
		hit.Top += 1 + len(pad)
		block.List = &hit
	}

	return block
}

// waitingFrame is the cells the box spends around the question's rows: the sides and two blank cells inside each.
const waitingFrame = 6

// waitingTool is the tool whose call the question in the composer's place asks about, "" when none waits.
func (s *session) waitingTool() string {
	if _, n, ok := s.waitingEntry(); ok {
		if ask, ok := dialog.ParseAsk(n); ok {
			return ask.Tool
		}
	}

	if tool, _, ok := s.reasonLines(); ok {
		return tool
	}

	return ""
}
