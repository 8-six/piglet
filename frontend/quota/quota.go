// Package quota is a provider's quota and the Quota overlay that shows it.
//
// The report is what the crush extension writes in the live file's "quota" object (the payload of the pig-crush:quota
// event, see docs/ref/quota.md): the plan's rate-limit windows, and the optional sections the provider returned, such as
// credits and spend, per-model limits, history, cache and other figures. Every figure is the provider's own; nothing
// here is computed from the session. The sidebar and the help row's chip read the same report.
//
// The overlay draws a bar per window and the sections that have data, and a detail page for a window, a model or a
// history.
package quota

import (
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

// Action is what the frontend does after a key in the Quota overlay.
type Action int

// The actions of View.Key.
const (
	None Action = iota
	Close
	Copy
)

// View is the Quota overlay: a bar per window, then the sections the provider returned (credits and spend, per-model
// limits, history, cache and other figures), and a detail page for a window, a model or a history. The zero value is
// ready; Open resets it.
type View struct {
	dialog.Pane // the page scrolls; Scroll, Page, Top and Bottom are its keys

	Data Data
	Now  time.Time
	// Hide names the sections the settings turn off.
	Hide   map[string]bool
	Cursor int // index into the items

	depth dialog.Depth // the detail page is one level down
	focus entry
	text  []string // the last page drawn, without colour, for the clipboard
}

// entry is a line that takes the focus: a section header, or a window, model or history row.
type entry struct {
	section string
	kind    string // "", "window", "model" or "series"; "" is the header
	index   int
}

const (
	kindWindow = "window"
	kindModel  = "model"
	kindSeries = "series"

	gutter       = 1
	barCells     = 1
	labelMax     = 14
	minBar       = 6
	percentWidth = 4 // "100%"
	sparkMax     = 24
)

//nolint:gochecknoglobals // fixed hints
var (
	hintDetails = dialog.Hint{Key: dialog.KeyEnter, Desc: "details"}
	hintCopy    = dialog.Hint{Key: "c", Desc: "copy"}

	listHints   = []dialog.Hint{dialog.HintChoose, hintDetails, hintCopy, dialog.HintClose}
	detailHints = []dialog.Hint{dialog.HintScroll, dialog.HintPages, hintCopy, dialog.HintBack}
)

// Open starts on the list page with the first item focused.
func (v *View) Open() {
	*v = View{Data: v.Data, Now: v.Now, Hide: v.Hide}
	v.Follow()
}

// Detailed reports whether the detail page shows.
func (v *View) Detailed() bool { return v.depth.Deep() }

// Text is the page as plain text, for the clipboard.
func (v *View) Text() string { return strings.Join(v.text, "\n") }

// Render draws the overlay centred in the screen; hover is the index of the item under the pointer, -1 for none.
func (v *View) Render(palette style.Palette, columns, rows, hover int) dialog.Block {
	width, height := dialog.Size(columns, rows)
	text := max(1, width-dialog.BorderCells-gutter*2-barCells)

	var layout pageLayout
	if v.Detailed() {
		layout = pageLayout{lines: v.detailLines(palette, text)}
	} else {
		layout = v.listLines(palette, text, hover)
	}

	v.text = make([]string, len(layout.lines))
	for i, line := range layout.lines {
		v.text[i] = ansi.Strip(line)
	}

	v.Fit(len(layout.lines), height)
	v.Reveal(layout.itemLine, v.Cursor)

	hints := listHints
	if v.Detailed() {
		hints = detailHints
	}

	lines := dialog.Render(palette, width, dialog.Frame{
		Title:     "Quota",
		TitleInfo: v.titleInfo(palette),
		Parts:     v.Visible(palette, layout.lines, text, gutter),
		Help:      dialog.HelpLine(palette, hints, width-dialog.BorderCells),
	})
	x, y := dialog.Place("", columns, rows, width, len(lines))

	return dialog.Block{Lines: lines, X: x, Y: y, List: v.hits(layout)}
}

// titleInfo is the provider and plan right of the title.
func (v *View) titleInfo(palette style.Palette) string {
	info := " " + palette.Fg(style.FgMostSubtle, Title(v.Data.Provider))
	if v.Data.Plan != "" {
		info += " " + palette.Fg(style.Separator, style.Bullet) + " " + palette.Fg(style.FgBase, v.Data.Plan)
	}

	return info
}
