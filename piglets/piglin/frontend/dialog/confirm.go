package dialog

import (
	"strconv"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/style"
)

// Choice is a dialog of one filterable list the frontend owns, such as the model overlay.
type Choice struct {
	Title    string
	Rows     []Row
	Selected int
	// Filter is the filter row's text, with its cursor and selection.
	Filter Input
	Hints  []Hint
	// Views are the lists that tab turns, and View the one showing; none for a single list.
	Views []string
	View  string
	// Status is a message about the list, "" for none.
	Status string
	// Steady draws the list at its full height, for rows that are still being read.
	Steady bool
}

// Choose draws c as Crush's picker dialog.
func (m *Modal) Choose(palette style.Palette, id string, c Choice, area Area) Block {
	ids := make([]string, len(c.Rows))
	for i := range ids {
		ids[i] = strconv.Itoa(i)
	}

	m.Query = &c.Filter

	views := make([]fe.SelectorTab, len(c.Views))
	for i, name := range c.Views {
		views[i] = fe.SelectorTab{ID: name, Label: name}
	}

	return m.picker(palette, id, picker{
		ids: ids, title: c.Title, searchable: true, query: c.Filter.Text, rows: c.Rows, selected: c.Selected,
		hints: c.Hints, steady: c.Steady, info: scopes(palette, views, c.View),
		heading: notes(palette, fe.Selector{Status: c.Status}, frameWidth(area)-BorderCells),
	}, area)
}

// Confirm is a dialog that asks a yes-or-no question and names what it acts on, such as the session to delete.
type Confirm struct {
	Title string
	Text  string
	Hints []Hint
}

// Confirm draws c in the shared dialog frame, centred in area, wrapping Text at word boundaries inside the frame.
func (m *Modal) Confirm(palette style.Palette, id string, c Confirm, area Area) Block {
	if m.id != id {
		m.id, m.scroll, m.tallest = id, Scroll{}, 0
	}

	width := frameWidth(area)
	inner := max(0, width-BorderCells)
	text := Wrap(palette, style.FgBase, c.Text, max(1, inner-padCells))

	for i := range text {
		text[i] = " " + text[i]
	}

	parts := append([]string{""}, text...)
	parts = append(parts, "")

	confirmKey := ""
	if len(c.Hints) > 0 {
		confirmKey = c.Hints[0].Key
	}

	lines := Render(palette, width, Frame{
		Title: c.Title, TitleToken: style.Error, Parts: parts,
		Help: helpLineWithKey(palette, c.Hints, inner, confirmKey, style.Error),
	})

	x, y := Place("", area, width, len(lines))

	return Block{Lines: lines, X: x, Y: y}
}

// Depth is how many pages deep an overlay is: 0 on its first page, one more for each drill-down (a preview, a detail).
type Depth struct{ level int }

// Push enters a sub-page.
func (d *Depth) Push() { d.level++ }

// Back leaves one sub-page, and reports true when there was none to leave: esc on the first page closes the overlay.
func (d *Depth) Back() (closed bool) {
	if d.level == 0 {
		return true
	}

	d.level--

	return false
}

// Deep reports whether a sub-page shows.
func (d *Depth) Deep() bool { return d.level > 0 }

// Level is how many sub-pages deep the overlay is, 0 on its first page.
func (d *Depth) Level() int { return d.level }

// Reset returns to the first page.
func (d *Depth) Reset() { d.level = 0 }
