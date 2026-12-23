package frontend

import (
	"slices"
	"strconv"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/chat"
	"github.com/8-six/piglin/frontend/editor"
	"github.com/8-six/piglin/frontend/keys"
	"github.com/8-six/piglin/frontend/modelpicker"
)

func editorNode(dock nodes) (fe.Editor, bool) {
	for _, e := range dock {
		if ed, ok := e.node.(fe.Editor); ok {
			return ed, true
		}
	}

	return fe.Editor{}, false
}

func isWorking(dock nodes) bool {
	return slices.ContainsFunc(dock, func(e entry) bool {
		_, ok := e.node.(fe.Working)

		return ok
	})
}

// hotIndex is the number the hovered dialog row names, -1 when none is hovered or it is not a number.
func (s *session) hotIndex() int {
	index, err := strconv.Atoi(s.hot.HoverOf(kindRow))
	if err != nil {
		return -1
	}

	return index
}

func (s *session) editorState() editor.State {
	ed, ok := editorNode(s.dock)
	hasText, busy := ok && ed.Text != "", isWorking(s.dock)

	switch {
	case busy && hasText:
		return editor.WorkingDrafting
	case busy:
		return editor.Working
	case hasText:
		return editor.Drafting
	default:
		return editor.Ready
	}
}

// capturingOverlay reports whether an extension overlay takes the keys from the dock.
func (s *session) capturingOverlay() bool {
	for _, e := range s.overlay {
		if o, ok := e.node.(fe.Overlay); ok && !o.NonCapturing {
			return true
		}
	}

	return false
}

// quietRows drops PiG's "Tool output: expanded" status.
func quietRows(lines []string) []string {
	if !slices.ContainsFunc(lines, chat.ToggleNoticeRow) {
		return lines
	}

	return slices.DeleteFunc(slices.Clone(lines), chat.ToggleNoticeRow)
}

// dockedAnchor marks an overlay that replaces the editor and takes its keys.
const dockedAnchor = "bottom-center"

// isDocked reports whether o takes the editor's place, framed at the editor's width, rather than floating.
func isDocked(o fe.Overlay) bool {
	return o.Anchor == dockedAnchor && !o.NonCapturing && !o.Fullscreen
}

// dockView lays the dock's nodes out top to bottom in width cells.
func (s *session) dockView(width int) (rows []string) {
	state := s.editorState()
	capturing := s.capturingOverlay()
	noted := false

	for _, e := range s.dock {
		switch n := e.node.(type) {
		case fe.Editor:
			from, to := s.sel.span(n.Text)
			s.editorRow = len(rows)
			opt := editor.Options{
				From: from, To: to, Blocks: s.live.cfg.ImageChips(), Hover: s.mouse.hoverBlock - 1,
				Starting: !n.Sendable && n.Text == "",
			}
			rows = append(rows, editor.ViewWith(s.palette, n, width, s.pick, state, opt)...)
		case fe.Lines:
			if capturing {
				continue
			}

			for _, line := range quietRows(withoutTodoWidget(n.Lines)) {
				rows = append(rows, strings.Replace(strings.TrimPrefix(line, " "), "Alt+Up", "alt+up", 1)) // the box has the margin
				noted = noted || strings.TrimSpace(ansi.Strip(line)) != ""
			}
		default:
		}
	}

	rows = s.trimBlankRows(rows)
	if noted { // beside queued messages the text keeps a blank row over the border
		rows = append(rows, "")
	}

	return rows
}

// redoState adds redo, which PiG's editor lacks.
type redoState struct {
	before  string // the text before the undo
	after   string // the text the undo left
	pending bool   // the undo is not yet seen in a frame
	ready   bool   // after is known
}

// dockedOverlay is the overlay that replaces the editor, if one shows.
func (s *session) dockedOverlay() (fe.Overlay, bool) {
	for _, e := range s.overlay {
		if o, ok := e.node.(fe.Overlay); ok && isDocked(o) {
			return o, true
		}
	}

	return fe.Overlay{}, false
}

// editAction carries out an editing key PiG's editor lacks: word deletes, document start and end, undo and redo.
func (s *session) editAction(input string, ed fe.Editor) bool {
	action, ok := editor.Decode(input)
	if !ok {
		return false
	}

	switch action {
	case editor.Undo:
		s.redo = redoState{before: ed.Text, pending: true}

		if s.env.Undo != nil {
			s.env.Undo()
		}
	case editor.Redo:
		if s.redo.ready && ed.Text == s.redo.after && s.env.Edit != nil {
			s.env.Edit(editor.ReplaceAll(ed.Text, s.redo.before))
			s.redo = redoState{}
		}
	case editor.DeleteWordBack, editor.DeleteWordForward, editor.DocStart, editor.DocEnd:
		s.sendEdit(action, ed)
	default:
	}

	return true
}

// sendEdit sends an edit action; a word delete removes a whole image block.
func (s *session) sendEdit(action editor.Action, ed fe.Editor) {
	if s.env.Edit == nil || s.blockEdit(action, ed) {
		return
	}

	if edit, changes := editor.ActionEdit(action, ed.Text, ed.Cursor); changes {
		s.env.Edit(edit)
	}
}

// blockEdit deletes a word next to an image block as a whole block; it reports whether it did.
func (s *session) blockEdit(action editor.Action, ed fe.Editor) bool {
	if !s.live.cfg.ImageChips() || s.env.Edit == nil || len(editor.Blocks(ed.Text)) == 0 {
		return false
	}

	field := editor.FieldAt(ed.Text, ed.Cursor, ed.Cursor)
	field.Blocks = true

	key := keys.Key{Name: keys.Backspace, Ctrl: true}
	if action == editor.DeleteWordForward {
		key.Name = keys.Delete
	}

	field.Press(key)

	if edit, changed := field.Edit(ed.Text); changed {
		s.env.Edit(edit)
	}

	return true
}

func footer(trees ...nodes) (fe.Footer, bool) {
	for _, tree := range trees {
		for _, e := range tree {
			if f, ok := e.node.(fe.Footer); ok {
				return f, true
			}
		}
	}

	return fe.Footer{}, false
}

// helpThinkingLabel is the level on the box: "" for a model that cannot reason, "Thinking Off" when off.
func helpThinkingLabel(level string) string {
	switch level {
	case "":
		return ""
	case thinkingOff:
		return "Thinking Off"
	default:
		return modelpicker.Capitalise(level)
	}
}
