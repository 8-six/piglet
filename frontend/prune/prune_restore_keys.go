package prune

import (
	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/keys"
)

// Action is what a key asks of the frontend.
type Action int

// The actions of [Restore.Key]. Bring is the silent /prune restore the frontend sends: only crush-cache-aware-prune can
// change what the requests carry.
const (
	None Action = iota
	Close
	Bring
)

//nolint:gochecknoglobals // fixed hints
var restoreHints = []dialog.Hint{dialog.HintChoose, {Key: "enter", Desc: "restore"}, dialog.HintClose}

// Key handles one key press. taken is false for what must reach PiG: terminal replies and ctrl+c.
func (r *Restore) Key(input string) (act Action, taken bool) {
	k, ok := keys.Parse(input)
	if !ok || k.Char("c") {
		return None, false
	}

	if k.Release {
		return None, true
	}

	if k.Plain() {
		if k.Text == "q" {
			return Close, true
		}

		r.move(dialog.ReadingCommand(k.Text))

		return None, true
	}

	switch cmd := dialog.Bind(k); cmd { //nolint:exhaustive // the moves, select and close act
	case dialog.CmdClose:
		return Close, true
	case dialog.CmdSelect:
		if r.Target() == "" {
			return None, true
		}

		return Bring, true
	default:
		r.move(cmd)
	}

	return None, true
}

// Click focuses the row at index and reports whether one is there, to restore.
func (r *Restore) Click(index int) bool {
	if index < 0 || index >= len(r.Calls) {
		return false
	}

	r.Cursor = index

	return true
}

// Scroll moves the focus by delta rows, for the mouse wheel.
func (r *Restore) Scroll(delta int) { r.Cursor = min(max(r.Cursor+delta, 0), max(len(r.Calls)-1, 0)) }

// Page moves the focus by whole views.
func (r *Restore) Page(pages int) { r.Scroll(pages * max(r.view, 1)) }

// Top focuses the newest call.
func (r *Restore) Top() { r.Cursor = 0 }

// Bottom focuses the oldest call.
func (r *Restore) Bottom() { r.Cursor = max(len(r.Calls)-1, 0) }

func (r *Restore) move(cmd dialog.Command) {
	switch cmd { //nolint:exhaustive // only the moves act
	case dialog.CmdUp, dialog.CmdDown, dialog.CmdPageUp, dialog.CmdPageDown, dialog.CmdTop, dialog.CmdBottom:
		r.Cursor = max(dialog.Step(len(r.Calls), r.Cursor, cmd), 0)
	default:
	}
}
