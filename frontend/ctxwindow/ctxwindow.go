// Package ctxwindow is the Context overlay and the context report behind it.
//
// The report is what the crush extension writes in the live file's "context" object (see docs/context.md): the window
// split into categories, with sub-rows and the biggest items of each. The sidebar and the help row read the same
// report.
//
// The overlay draws the window as a map of cells, the usage list, the Pruning section from the crush-cache-aware-prune
// report, and a preview page for one category.
package ctxwindow

import (
	"time"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/prune"
	"github.com/8-six/pig-crush/frontend/style"
)

// Action is what the frontend does after a key in the Context overlay.
type Action int

// The actions of View.Key.
const (
	None Action = iota
	Close
	Copy
	Refresh
	// OpenItem asks the frontend to read the focused item's file (ItemPath) and hand it to ShowItem.
	OpenItem
)

// View is the Context overlay: the window as a grid of cells, the flat usage list, and a preview page of the biggest
// items of one category. The zero value is ready; Open resets it.
type View struct {
	dialog.Pane

	Data   Data
	Basis  Basis
	Zoom   bool
	Grid   string      // "blocks", "compact" or "off"
	Cursor int         // index into the visible items of the list
	Prune  *prune.Data // the crush-cache-aware-prune report; the Pruning section shows when it has something
	Now    time.Time   // the clock the cache's age is counted against

	depth   dialog.Depth // the preview page is one level down, an item's reading page two
	focus   int          // index into Data.Categories of the preview page
	item    int          // index into the focused category's Preview of the item the keys are on
	reading *reading     // the item's full text while its reading page shows
	jump    bool         // the next Render scrolls the Pruning section to the top
}

// Open starts on the list page with the first item focused.
func (v *View) Open() {
	*v = View{Data: v.Data, Grid: v.Grid, Prune: v.Prune, Now: v.Now}
	v.Restart()
}

// Previewing reports whether the preview page shows.
func (v *View) Previewing() bool { return v.depth.Deep() }

// Text is what c copies: the item's full text on its reading page, the table as plain text elsewhere.
func (v *View) Text() string {
	if v.Reading() {
		return v.reading.text
	}

	return v.Data.Text(v.Basis)
}

const (
	pad          = 1
	barCells     = 1
	tokenWidth   = 7 // width of the token column
	percentWidth = 6
	minGrid      = 8 // narrower than this cells and the grid is left out
)

//nolint:gochecknoglobals // fixed hints
var (
	listHints = []dialog.Hint{
		dialog.HintChoose,
		{Key: dialog.KeyEnter, Desc: "preview"},
		hintCopy,
		{Key: "w", Desc: "window/content %"},
		{Key: "z", Desc: "zoom"},
		dialog.HintClose,
	}
	hintCopy     = dialog.Hint{Key: "c", Desc: "copy"}
	previewHints = []dialog.Hint{
		dialog.HintChoose,
		{Key: dialog.KeyEnter, Desc: "open"},
		dialog.HintPages,
		hintCopy,
		dialog.HintBack,
	}
	readingHints = []dialog.Hint{dialog.HintScroll, dialog.HintPages, hintCopy, dialog.HintBack}
)

// pageLayout is what the page's lines came to: the rows, and where the focusable ones are.
type pageLayout struct {
	lines []string
	// itemLine is the line of each visible item; tableFrom and tableTo bound the list's lines.
	itemLine           []int
	tableFrom, tableTo int
	rowAt              []string // item index of each line from tableFrom, "" for lines with none
	pruneAt            int      // line of the Pruning header, 0 when the section is absent
}

// Render draws the overlay centred in the screen; hover is the index of the item under the pointer, -1 for none.
func (v *View) Render(palette style.Palette, columns, rows, hover int) dialog.Block {
	width, height := dialog.Size(columns, rows)
	text := max(1, width-dialog.BorderCells-pad*2-barCells)

	var layout pageLayout

	switch {
	case v.Reading():
		layout = v.readingLines(palette, text)
	case v.Previewing():
		layout = v.previewLines(palette, text, hover)
	default:
		layout = v.listLines(palette, text, hover)
	}

	v.Fit(len(layout.lines), height)

	if v.jump && layout.pruneAt > 0 {
		v.Jump(layout.pruneAt)
	}

	v.jump = false

	focused := v.Cursor
	if v.Previewing() {
		focused = v.item
	}

	v.Reveal(layout.itemLine, focused)

	hints := listHints

	switch {
	case v.Reading():
		hints = readingHints
	case v.Previewing():
		hints = previewHints
	default: // the list page
	}

	lines := dialog.Render(palette, width, dialog.Frame{
		Title: "Context",
		Parts: v.Visible(palette, layout.lines, text, pad),
		Help:  dialog.HelpLine(palette, hints, width-dialog.BorderCells),
	})
	x, y := dialog.Place("", columns, rows, width, len(lines))

	return dialog.Block{Lines: lines, X: x, Y: y, List: v.hits(layout)}
}
