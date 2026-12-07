package prune

import (
	"slices"
	"strconv"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

// Restore is the Pruned overlay: the tool calls whose results pruning replaced, newest first. Enter or a click on one
// asks crush-cache-aware-prune to bring its full result back from the next request on. The zero value is ready; Open
// resets it.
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

// Render draws the overlay centred in the screen; hover is the index of the row under the pointer, -1 for none.
func (r *Restore) Render(palette style.Palette, columns, rows, hover int) dialog.Block {
	width, height := dialog.Size(columns, rows)
	inner := width - dialog.BorderCells - 2 //nolint:mnd // one cell of padding on each side

	calls := r.rows()
	r.Cursor = min(max(r.Cursor, 0), max(len(calls)-1, 0))

	var parts []string

	var hit *dialog.ListHit

	if len(calls) == 0 {
		r.view = 1
		parts = []string{" " + palette.Fg(style.FgSubtle, emptyRestore)}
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
		Title: "Pruned Results",
		Parts: parts,
		Help:  dialog.HelpLine(palette, restoreHints, width-dialog.BorderCells),
	})
	x, y := dialog.Place("", columns, rows, width, len(lines))

	return dialog.Block{Lines: lines, X: x, Y: y, List: hit}
}

// emptyRestore is the overlay's text while nothing is pruned.
const emptyRestore = "Nothing is pruned."

// rows are the calls newest first.
func (r *Restore) rows() []Call {
	calls := slices.Clone(r.Calls)
	slices.Reverse(calls)

	return calls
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
