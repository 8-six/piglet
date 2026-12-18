package frontend

// The question the agent waits on, in the composer's place: in the box layout pig-agents' permission prompt and the
// reason it asks for after "No, and tell the agent what to do instead" take the composer's place as the ask dialog does,
// so the chat above stays in view while the user answers. Pickers (commands, model, keys) still float over the chat.

import (
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/style"
)

// waitsInBox reports whether the layout draws a question the agent waits on in the composer's place.
func waitsInBox() bool { return layoutVariant == "box" && style.Mix }

// waitingEntry is the dock's permission selector, when the box layout draws it in the composer's place.
func (s *session) waitingEntry() (string, fe.Selector, bool) {
	if !waitsInBox() {
		return "", fe.Selector{}, false
	}

	for _, e := range s.dock {
		if n, ok := e.node.(fe.Selector); ok && dialog.IsPermission(n) && !s.drawsNative(e.id) {
			return e.id, n, true
		}
	}

	return "", fe.Selector{}, false
}

// reasonLines is the dock's text while PiG asks why a call is denied: the tool and what is typed so far.
func (s *session) reasonLines() (tool, text string, ok bool) {
	if !waitsInBox() {
		return "", "", false
	}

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

		if ask, ok := dialog.ParseAsk(n.Title); ok {
			s.lastAsk = ask
		}

		return dialog.PermissionPrompt(s.palette, id, n, width, s.modal.Hover), true
	}

	if tool, text, ok := s.reasonLines(); ok {
		ask := s.lastAsk
		if ask.Tool != tool {
			ask = dialog.Ask{Tool: tool}
		}

		n := len([]rune(text))

		return dialog.ReasonPrompt(s.palette, ask, dialog.Input{Text: text, Cursor: n, Anchor: n}, width), true
	}

	return dialog.Waiting{}, false
}

// waitingNow reports whether a question waits in the composer's place.
func (s *session) waitingNow() bool {
	if _, _, ok := s.waitingEntry(); ok {
		return true
	}

	_, _, ok := s.reasonLines()

	return ok
}

// waitingBlock draws the question in the box: the composer's borders with the kind of call on the left of the top
// border and the counts on its right, the mode and the model on the bottom border, the question's rows between them
// over a blank row, and its keys moved to the row under the box. The block's list is where its choices are, for clicks.
func (s *session) waitingBlock(w dialog.Waiting, width int) dialog.Block {
	p := s.palette
	foot := s.currentFooter()
	title := s.boxTitle(foot)

	counts := title.counts
	if ansi.StringWidth(counts) > (width-6)/2 { //nolint:mnd // half the border, past the corners
		counts = shortWorkTitle(s.live.view(), foot)
	}

	if counts != "" {
		counts = p.Fg(style.TextMuted, "▸ "+counts)
	}

	edge := p.Fg(style.Separator, "│")
	inner := max(0, width-waitingFrame) // the text column, inside "│ " and " │" as on the work pages
	row := func(text string) string {
		return edge + " " + dialog.PadTo(ansi.Truncate(text, inner, ""), inner) + " " + edge
	}

	lines := make([]string, 0, len(w.Rows)+4) //nolint:mnd // the borders and the blank rows
	lines = append(lines, boxBorder(p, width, "╭", "╮", p.Bold(style.Primary, w.Title), counts), row(""))

	for _, text := range w.Rows {
		lines = append(lines, row(text))
	}

	lines = append(lines, row(""), boxBorder(p, width, "╰", "╯", title.mode, title.model))

	block := dialog.Block{Lines: lines, Docked: true}
	if w.List != nil {
		hit := *w.List
		hit.Top += 2 //nolint:mnd // the top border and the blank row under it
		block.List = &hit
	}

	return block
}

// waitingFrame is the cells the box spends around the question's rows: the sides and a blank cell inside each.
const waitingFrame = 4

// waitingTool is the tool whose call the question in the composer's place asks about, "" when none waits.
func (s *session) waitingTool() string {
	if _, n, ok := s.waitingEntry(); ok {
		if ask, ok := dialog.ParseAsk(n.Title); ok {
			return ask.Tool
		}
	}

	if tool, _, ok := s.reasonLines(); ok {
		return tool
	}

	return ""
}
