// Package prune is the pig-prune report as truffle-core writes it in the live file's "prune"
// object (see docs/ref/prune.md), and what the Context overlay draws from it: tokens saved by kind, the cache's age
// and what is left of its lifetime, the gate's verdict and the Pruning section of the Context overlay.
package prune

import (
	"slices"
	"strconv"

	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/keys"
	"github.com/8-six/truffle/frontend/states"
	"github.com/8-six/truffle/frontend/style"
)

// Restore is the Pruned overlay: the tool calls whose results pruning replaced, newest first. Enter or a click on one
// asks pig-prune to bring its full result back from the next request on.
type Restore struct {
	Calls  []Call // as the report lists them, oldest first
	Cursor int    // index into the rows, newest first

	scroll dialog.Scroll
	view   int
}

// Open starts with the newest call focused.
func (r *Restore) Open() { *r = Restore{Calls: r.Calls} }

// Target is the ID of the focused call, "" when nothing is pruned.
func (r *Restore) Target() string {
	rows := r.rows()
	if len(rows) == 0 {
		return ""
	}

	return rows[min(max(r.Cursor, 0), len(rows)-1)].ID
}

// Render draws the overlay centred in area; hover is the index of the row under the pointer, -1 for none.
func (r *Restore) Render(palette style.Palette, area dialog.Area, hover int) dialog.Block {
	width, height := dialog.Size(area)
	inner := width - dialog.BorderCells - 2 //nolint:mnd // one cell of padding on each side

	calls := r.rows()
	r.Cursor = min(max(r.Cursor, 0), max(len(calls)-1, 0))

	var parts []string

	var hit *dialog.ListHit

	if len(calls) == 0 {
		r.view = 1

		for _, line := range states.Empty(palette, "Nothing is pruned", "", inner) {
			parts = append(parts, " "+line)
		}
	} else {
		list := make([]dialog.Row, len(calls))
		for i, c := range calls {
			list[i] = dialog.Row{Title: callTitle(c), Note: c.Kind, Info: style.Compact(c.Tokens), Hover: i == hover}
		}

		r.view = dialog.FitView(len(list), height)
		offset := r.scroll.Follow(len(list), r.Cursor, r.view)

		for _, line := range dialog.List(palette, list, r.Cursor, offset, r.view, inner) {
			parts = append(parts, " "+line)
		}

		hit = &dialog.ListHit{Top: dialog.FrameTop, Rows: rowIDs(offset, min(len(list), offset+r.view)), Selected: -1}
	}

	lines := dialog.Render(palette, width, dialog.Frame{
		Title: "Pruned Results", Parts: parts, Help: dialog.HelpLine(palette, restoreHints, width-dialog.BorderCells),
	})
	x, y := dialog.Place("", area, width, len(lines))

	return dialog.Block{Lines: lines, X: x, Y: y, List: hit}
}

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

// callTitle is "turn 3 read src/main.go": the turn, the tool and the file it touched.
func callTitle(c Call) string {
	title := "turn " + strconv.Itoa(c.Turn) + " " + c.Tool
	if c.Target != "" {
		title += " " + c.Target
	}

	return title
}

// rowIDs are the mouse targets of the drawn rows: their indexes.
func rowIDs(from, to int) []string {
	ids := make([]string, 0, to-from)
	for i := from; i < to; i++ {
		ids = append(ids, strconv.Itoa(i))
	}

	return ids
}

// Action is what a key asks of the frontend.
type Action int

// The actions of [Restore.Key].
const (
	None Action = iota
	Close
	Bring
)

//nolint:gochecknoglobals // fixed hints
var restoreHints = []dialog.Hint{dialog.HintChoose, {Key: "enter", Desc: "restore"}, dialog.HintClose}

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

// rows are the calls newest first.
func (r *Restore) rows() []Call {
	calls := slices.Clone(r.Calls)
	slices.Reverse(calls)

	return calls
}

func (r *Restore) move(cmd dialog.Command) {
	switch cmd { //nolint:exhaustive // only the moves act
	case dialog.CmdUp, dialog.CmdDown, dialog.CmdPageUp, dialog.CmdPageDown, dialog.CmdTop, dialog.CmdBottom:
		r.Cursor = max(dialog.Step(len(r.Calls), r.Cursor, cmd), 0)
	default:
	}
}
