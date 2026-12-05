package frontend

import (
	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/editor"
)

// redoState remembers the text an undo took away, so ctrl+shift+z can put it back while nothing else was typed:
// PiG's editor has an undo and no redo.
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
		if edit, changes := editor.ActionEdit(action, ed.Text, ed.Cursor); changes && s.env.Edit != nil {
			s.env.Edit(edit)
		}
	default:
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
