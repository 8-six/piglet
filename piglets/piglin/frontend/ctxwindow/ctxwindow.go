// Package ctxwindow is the Context overlay and the context report behind it.
package ctxwindow

import (
	"strings"
	"time"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/prune"
	"github.com/8-six/piglin/frontend/quota"
	"github.com/8-six/piglin/frontend/style"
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

// View is the Context overlay. The zero value is ready.
type View struct {
	dialog.Pane

	Data   Data
	Basis  Basis
	Zoom   bool
	Grid   string      // "blocks", "compact" or "off"
	Cursor int         // index into the visible items of the list
	Prune  *prune.Data // the pig-prune report; the Pruning section shows when it has something
	Quota  quota.View
	Now    time.Time // the clock the cache's age is counted against

	depth       dialog.Depth // the preview page is one level down, an item's reading page two
	focus       int          // index into Data.Categories of the preview page
	child       string       // a tool name limits the preview to that sub-row
	item        int          // index into the focused category's Preview of the item the keys are on
	reading     *reading     // the item's full text while its reading page shows
	jump        bool         // the next Render scrolls the Pruning section to the top
	pruningOpen bool
}

// Open starts on the list page with the first item focused.
func (v *View) Open() {
	*v = View{Data: v.Data, Grid: v.Grid, Prune: v.Prune, Quota: v.Quota, Now: v.Now}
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
		{Key: "r", Desc: "refresh"},
		dialog.HintClose,
	}
	hintCopy     = dialog.Hint{Key: "c", Desc: "copy"}
	previewHints = []dialog.Hint{
		dialog.HintChoose, {Key: dialog.KeyEnter, Desc: "open"}, dialog.HintPages, hintCopy, dialog.HintBack,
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

// Render draws the overlay centred in area; hover is the index of the item under the pointer, -1 for none.
func (v *View) Render(palette style.Palette, area dialog.Area, hover int) dialog.Block {
	width, height := dialog.Size(area)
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

	help := dialog.HelpRows(palette, v.hints(), width-dialog.BorderCells)
	v.Fit(len(layout.lines), height-len(help)+1)

	if v.jump && layout.pruneAt > 0 {
		v.Jump(layout.pruneAt)
	}

	v.jump = false

	focused := v.Cursor
	if v.Previewing() {
		focused = v.item
	}

	v.Reveal(layout.itemLine, focused)

	lines := dialog.Render(palette, width, dialog.Frame{
		Title: "Context", Meta: palette.Fg(style.FgSubtle, v.Data.Model),
		Parts: v.Visible(palette, layout.lines, text, pad),
		Help:  strings.Join(help, "\n"),
	})
	x, y := dialog.Place("", area, width, len(lines))

	return dialog.Block{Lines: lines, X: x, Y: y, List: v.hits(layout)}
}

// hints are the keys of the page that shows.
func (v *View) hints() []dialog.Hint {
	switch {
	case v.Reading():
		return readingHints
	case v.Previewing():
		return previewHints
	case v.Data.Empty():
		return []dialog.Hint{dialog.HintClose}
	default:
		return listHints
	}
}

// reading is an item's full text, shown on the reading page below the preview.
type reading struct {
	item Item
	text string
}
