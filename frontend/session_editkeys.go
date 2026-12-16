package frontend

import (
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/chat"
	"github.com/8-six/pig-crush/frontend/editor"
	"github.com/8-six/pig-crush/frontend/keys"
)

// redoState remembers the text an undo took away, so ctrl+shift+z can put it back while nothing else was typed: PiG's
// editor has an undo and no redo.
type redoState struct {
	before  string // the text before the undo
	after   string // the text the undo left
	pending bool   // the undo is not yet seen in a frame
	ready   bool   // after is known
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

// sendEdit makes the edit of an action that changes the text or the cursor; a word delete next to an image block takes
// the whole block.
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

// noteUndo records what an undo left once a frame shows it.
func (s *session) noteUndo() {
	if !s.redo.pending {
		return
	}

	if ed, ok := editorNode(s.dock); ok && ed.Text != s.redo.before {
		s.redo.after, s.redo.pending, s.redo.ready = ed.Text, false, true
	}
}

// legacyEscapeCtrlU is what a legacy terminal sends when Escape is pressed right before ctrl+u: ESC and the control
// byte 0x15 in one sequence, which PiG reads as alt+ctrl+u.
const legacyEscapeCtrlU = "\x1b\x15"

// escapeCtrlU carries out Escape then ctrl+u when a legacy terminal sends both keys in one sequence. Escape closes the
// completion list and ctrl+u cuts the line to its start, so the composer is left empty.
func (s *session) escapeCtrlU(input string, ed fe.Editor) bool {
	if input != legacyEscapeCtrlU {
		return false
	}

	base, field := s.composerField(ed)
	field.Press(keys.Key{Name: keys.Text, Text: "u", Ctrl: true})
	s.applyField(base, field)

	return true
}

// editOrScroll gives a key to the frontend's editing keys, or to the chat's scroll keys: ctrl+home and ctrl+end scroll
// the chat while the editor is empty and move the cursor otherwise.
func (s *session) editOrScroll(input string) bool {
	ed, hasEditor := editorNode(s.dock)

	if hasEditor && s.escapeCtrlU(input, ed) {
		return true
	}

	if key, ok := chat.DecodeKey(input); ok && (key == chat.KeyTop || key == chat.KeyBottom) &&
		(!hasEditor || ed.Text == "") {
		s.chat.Press(key)
		_ = s.paint() // a failed repaint is retried by the next one

		return true
	}

	if hasEditor && s.editAction(input, ed) {
		return true
	}

	if !s.chat.HandleKey(input) {
		return false
	}

	_ = s.paint() // a failed repaint is retried by the next one

	return true
}
