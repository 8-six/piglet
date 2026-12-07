package checkpoints

import (
	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/keys"
)

// Action is what the frontend does after a key in the overlay.
type Action int

// The actions of [View.Key]. Undo, Redo and Restore are silent commands the frontend sends to PiG; an overlay cannot
// restore files itself, because only an extension can write them.
const (
	None Action = iota
	Close
	Undo
	Redo
	Restore
	// Diff asks the frontend to read the focused file's diff and open it with [View.ShowDiff].
	Diff
)

//nolint:gochecknoglobals // fixed hints
var (
	hintFiles   = dialog.Hint{Key: dialog.KeyEnter, Desc: "files"}
	hintDiff    = dialog.Hint{Key: dialog.KeyEnter, Desc: "diff"}
	hintRestore = dialog.Hint{Key: "s", Desc: "restore"}
	hintUndo    = dialog.Hint{Key: "u", Desc: "undo"}
	hintRedo    = dialog.Hint{Key: "r", Desc: "redo"}

	listHints        = []dialog.Hint{dialog.HintChoose, hintFiles, hintRestore, hintUndo, hintRedo, dialog.HintClose}
	undoneHints      = []dialog.Hint{dialog.HintChoose, hintFiles, hintUndo, hintRedo, dialog.HintClose}
	detailHints      = []dialog.Hint{dialog.HintChoose, hintDiff, hintRestore, hintUndo, hintRedo, dialog.HintBack}
	undoneDetailHint = []dialog.Hint{dialog.HintChoose, hintDiff, hintUndo, hintRedo, dialog.HintBack}
	diffHints        = []dialog.Hint{dialog.HintScroll, dialog.HintPages, dialog.HintBack}
)

// Click focuses the row at index and opens its files.
func (v *View) Click(index int) {
	if v.Detailed() || index < 0 || index >= len(v.items()) {
		return
	}

	v.Cursor = index
	v.activate()
}

// Key handles one key press. taken is false for what must reach PiG: terminal replies and ctrl+c.
func (v *View) Key(input string) (act Action, taken bool) {
	k, ok := keys.Parse(input)
	if !ok || k.Char("c") {
		return None, false
	}

	if k.Release {
		return None, true
	}

	if k.Plain() {
		return v.plain(k.Text), true
	}

	cmd := dialog.Bind(k)

	if cmd == dialog.CmdClose || (k.Name == keys.Backspace && v.Detailed()) {
		if v.back() {
			return Close, true
		}

		return None, true
	}

	return v.command(cmd), true
}

// plain handles a printable key: the actions, q to leave and the reading keys.
func (v *View) plain(text string) Action {
	switch text {
	case "q":
		if v.back() {
			return Close
		}
	case "u":
		return Undo
	case "r":
		return Redo
	case "s":
		if v.canRestore() {
			return Restore
		}
	default:
		return v.command(dialog.ReadingCommand(text))
	}

	return None
}

// canRestore reports whether the target is a checkpoint an undo can restore, not an undone one.
func (v *View) canRestore() bool {
	if v.Detailed() {
		_, undone, ok := v.Data.ByID(v.focus)

		return ok && !undone
	}

	it, ok := v.current()

	return ok && !it.undone
}

// command acts on a move or select; on the file list, select asks for the focused file's diff.
func (v *View) command(cmd dialog.Command) Action {
	switch {
	case v.Diffing():
		v.scrollDetail(cmd)
	case v.Detailed():
		return v.fileCommand(cmd)
	default:
		v.listCommand(cmd)
	}

	return None
}

func (v *View) listCommand(cmd dialog.Command) {
	switch cmd { //nolint:exhaustive // only the moves and select act on the list
	case dialog.CmdUp, dialog.CmdDown, dialog.CmdPageUp, dialog.CmdPageDown, dialog.CmdTop, dialog.CmdBottom:
		v.Cursor = max(dialog.Step(len(v.items()), v.Cursor, cmd), 0)
		v.Follow()
	case dialog.CmdSelect, dialog.CmdRight:
		v.activate()
	default:
	}
}

// fileCommand moves the focus over the files, scrolls by pages, and asks for the diff on select.
func (v *View) fileCommand(cmd dialog.Command) Action {
	cp, _, _ := v.Data.ByID(v.focus)

	switch cmd { //nolint:exhaustive // the moves, the pages and select act on the file list
	case dialog.CmdUp, dialog.CmdDown, dialog.CmdTop, dialog.CmdBottom:
		v.file = max(dialog.Step(len(cp.Files), v.file, cmd), 0)
		v.Follow()
	case dialog.CmdSelect, dialog.CmdRight:
		if _, ok := v.DiffTarget(); ok {
			return Diff
		}
	default:
		v.scrollDetail(cmd)
	}

	return None
}

func (v *View) scrollDetail(cmd dialog.Command) {
	switch cmd { //nolint:exhaustive // only the moves scroll
	case dialog.CmdUp:
		v.Scroll(-1)
	case dialog.CmdDown:
		v.Scroll(1)
	case dialog.CmdPageUp:
		v.Page(-1)
	case dialog.CmdPageDown:
		v.Page(1)
	case dialog.CmdTop:
		v.Top()
	case dialog.CmdBottom:
		v.Bottom()
	case dialog.CmdLeft:
		v.back()
	default:
	}
}

// hints are the footer keys of the page; restore shows only where it can act.
func (v *View) hints() []dialog.Hint {
	switch {
	case v.Diffing():
		return diffHints
	case v.Detailed() && v.canRestore():
		return detailHints
	case v.Detailed():
		return undoneDetailHint
	case v.canRestore():
		return listHints
	default:
		return undoneHints
	}
}
