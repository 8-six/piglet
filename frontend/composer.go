package frontend

import (
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/truffle/frontend/editor"
	"github.com/8-six/truffle/frontend/keys"
)

// selectionTrust is how long a selection survives a frame that shows other text: PiG applies an Edit a moment after the
// frontend sends it, so the frame right after a key may still show the old text.
const selectionTrust = 500 * time.Millisecond

// composerSel is the selection in PiG's editor, which has none of its own.
type composerSel struct {
	active         bool
	anchor, cursor int
	text           string // the text the offsets belong to, as the frontend last set it
	at             time.Time
}

// span returns the selected units, or an empty range for text that is not the selection's.
func (c composerSel) span(text string) (from, to int) {
	if !c.active || c.text != text {
		return 0, 0
	}

	return min(c.anchor, c.cursor), max(c.anchor, c.cursor)
}

// forgetSelection drops the selection once the editor shows other text than it was made for.
func (s *session) forgetSelection(ed fe.Editor) {
	if s.sel.active && s.sel.text != ed.Text && time.Since(s.sel.at) > selectionTrust {
		s.sel = composerSel{}
	}
}

// composerKey carries out the keys that make or change a selection in the editor and reports whether it took input.
func (s *session) composerKey(input string, ed fe.Editor) bool {
	key, ok := keys.Parse(input)
	if !ok || key.Release || s.env.Edit == nil {
		return false
	}

	base, field := s.composerField(ed)

	if s.blockPress(key, &field, base) {
		return true
	}

	switch {
	case key.Shift && isMove(key):
		field.Press(key)
	case !field.HasSelection():
		return false
	case key.Char("c"):
		s.copySelection(field)

		return true
	case key.Char("x"):
		s.copySelection(field)
		field.DeleteSelection()
	default:
		if !field.Press(key) {
			s.sel = composerSel{}

			return false
		}
	}

	s.applyField(base, field)

	return true
}

// composerField is the editor's text, or the selection's while one is active, as a field that treats an image path as
// one cell when the setting is on.
func (s *session) composerField(ed fe.Editor) (base string, field editor.Field) {
	base, cursor, anchor := ed.Text, ed.Cursor, ed.Cursor
	if s.sel.active {
		base, cursor, anchor = s.sel.text, s.sel.cursor, s.sel.anchor
	}

	field = editor.FieldAt(base, cursor, anchor)
	field.Blocks = s.live.cfg.ImageChips()

	return base, field
}

// blockPress takes a key next to an image block that PiG would treat as many characters, and reports it did.
func (s *session) blockPress(key keys.Key, field *editor.Field, base string) bool {
	if !field.Blocks || !isBlockKey(key) || field.HasSelection() || len(editor.Blocks(base)) == 0 {
		return false
	}

	field.Press(key)
	s.applyField(base, *field)

	return true
}

// isBlockKey is a key whose effect next to an image block differs from PiG's: it must treat the path as one cell.
func isBlockKey(key keys.Key) bool {
	switch key.Name { //nolint:exhaustive // only these four keys
	case keys.Left, keys.Right, keys.Backspace, keys.Delete:
		return true
	default:
		return false
	}
}

func isMove(key keys.Key) bool {
	switch key.Name { //nolint:exhaustive // only the moving keys matter
	case keys.Left, keys.Right, keys.Up, keys.Down, keys.Home, keys.End:
		return true
	default:
		return false
	}
}

// applyField sends the field's text and cursor to PiG's editor and remembers its selection.
func (s *session) applyField(base string, field editor.Field) {
	edit, _ := field.Edit(base)
	s.env.Edit(edit)

	s.sel = composerSel{
		active: field.HasSelection(), anchor: field.AnchorUnits(), cursor: field.CursorUnits(),
		text: field.String(), at: time.Now(),
	}

	_ = s.paint() // a failed repaint is retried by the next one
}
