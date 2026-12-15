// Package checkpoints is the Checkpoints overlay and the crush-checkpoints report behind it.
//
// The report is what the crush extension writes in the live file's "checkpoints" object (see docs/ref/checkpoints.md):
// the prompts whose file changes can be undone and the ones already undone. The sidebar draws from the same report.
//
// The overlay draws each checkpoint with its time, files and size, a page with the files of one checkpoint, and the
// keys that restore, undo and redo.
package checkpoints

import (
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

// View is the Checkpoints overlay. The zero value is ready; Open resets it.
type View struct {
	dialog.Pane // the page scrolls; Scroll, Page, Top and Bottom are its keys

	Data Data
	Now  time.Time
	// Cursor is the index into the items: the checkpoints, then the undone ones.
	Cursor int

	depth    dialog.Depth // the file list of one checkpoint is one level down, the diff of one file two
	focus    int          // id of the checkpoint whose files show
	file     int          // index of the focused file on the file list
	diff     []string     // the lines of the diff page, nil while it does not show
	diffPath string       // the file the diff page shows
}

// item is a row that takes the focus: a checkpoint, or an undone one.
type item struct {
	cp     Checkpoint
	undone bool
}

const (
	pad      = 1
	barCells = 1 // the scrollbar column
)

// Open starts on the list page with the newest checkpoint focused.
func (v *View) Open() {
	*v = View{Data: v.Data, Now: v.Now}
	v.Follow()
}

// Detailed reports whether the file list of one checkpoint shows.
func (v *View) Detailed() bool { return v.depth.Deep() }

// Target is the id of the checkpoint a Restore acts on: the focused one, or the one whose files show.
func (v *View) Target() int {
	if v.Detailed() {
		return v.focus
	}

	if it, ok := v.current(); ok {
		return it.cp.ID
	}

	return 0
}

// Render draws the overlay centred in the screen; hover is the index of the row under the pointer, -1 for none.
func (v *View) Render(palette style.Palette, columns, rows, hover int) dialog.Block {
	width, height := dialog.Size(columns, rows)
	text := max(1, width-dialog.BorderCells-pad*2-barCells)

	if _, _, ok := v.Data.ByID(v.focus); v.Detailed() && !ok {
		v.depth.Reset() // the checkpoint is gone: a newer undo or a prompt dropped it
		v.diff, v.diffPath = nil, ""
	}

	var layout layout

	switch {
	case v.Diffing():
		layout = v.diffLines(palette, text)
	case v.Detailed():
		layout = v.detailLines(palette, text, hover)
	default:
		layout = v.listLines(palette, text, hover)
	}

	v.Fit(len(layout.lines), height)
	v.Reveal(layout.itemLine, v.focusIndex())

	lines := dialog.Render(palette, width, dialog.Frame{
		Title:     "Checkpoints",
		TitleInfo: v.titleInfo(palette),
		Parts:     v.Visible(palette, layout.lines, text, pad),
		Help:      dialog.HelpLine(palette, v.hints(), width-dialog.BorderCells),
	})
	x, y := dialog.Place("", columns, rows, width, len(lines))

	return dialog.Block{Lines: lines, X: x, Y: y, List: v.hits(layout)}
}

// items are the rows that take the focus, in order: the checkpoints newest first, then the undone ones.
func (v *View) items() []item {
	out := make([]item, 0, len(v.Data.Checkpoints)+len(v.Data.Undone))

	for _, cp := range v.Data.Checkpoints {
		out = append(out, item{cp: cp})
	}

	for _, cp := range v.Data.Undone {
		out = append(out, item{cp: cp, undone: true})
	}

	return out
}

func (v *View) current() (item, bool) {
	items := v.items()
	if len(items) == 0 {
		return item{}, false
	}

	return items[min(max(v.Cursor, 0), len(items)-1)], true
}

func (v *View) activate() {
	it, ok := v.current()
	if !ok {
		return
	}

	v.focus = it.cp.ID
	v.file = 0
	v.Restart()
	v.depth.Push()
}

// back leaves the diff page or the file list, and reports true on the list page, where esc closes the overlay.
func (v *View) back() (closed bool) {
	if v.depth.Back() {
		return true
	}

	v.diff, v.diffPath = nil, ""
	v.Restart()

	return false
}

// focusIndex is the focused item of the page: the checkpoint on the list, the file on the file list, none on a diff.
func (v *View) focusIndex() int {
	switch {
	case v.Diffing():
		return -1
	case v.Detailed():
		return v.file
	default:
		return v.Cursor
	}
}

// titleInfo is the count and size right of the title.
func (v *View) titleInfo(palette style.Palette) string {
	if v.Diffing() {
		return " " + palette.Fg(style.FgMostSubtle, v.diffPath)
	}

	if !v.Data.Enabled || v.Data.Count() == 0 {
		return ""
	}

	return " " + palette.Fg(style.FgMostSubtle, v.Data.Summary())
}

// layout is what the page's lines came to: the rows, and which line holds which item.
type layout struct {
	lines    []string
	itemLine []int    // line of each item
	rowAt    []string // item index of each line, "" for lines with none
}

// cut is s cut to width cells.
func cut(s string, width int) string { return ansi.Truncate(s, max(width, 0), style.Ellipsis) }
