package agents

import (
	"slices"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/keys"
	"github.com/8-six/piglin/frontend/style"
)

// View is the Agents overlay. The zero value is ready; Open resets it.
type View struct {
	dialog.Pane // the page scrolls; Scroll, Page, Top and Bottom are its keys

	Data Data
	// Cursor is the index into the modes.
	Cursor int

	depth dialog.Depth // the page of one mode is one level down
	focus string       // the name of the mode whose page shows
}

const (
	pad      = 1
	barCells = 1 // the scrollbar column
)

// Open starts on the list page with the first item focused.
func (v *View) Open() {
	*v = View{Data: v.Data}
	v.Follow()
}

// Detailed reports whether the page of one mode shows.
func (v *View) Detailed() bool { return v.depth.Deep() }

// Target is the name of the mode an action switches to.
func (v *View) Target() string {
	m, _ := v.current()

	return m.Name
}

// Render draws the overlay centred in area; hover is the index of the row under the pointer, -1 for none.
func (v *View) Render(palette style.Palette, area dialog.Area, hover int) dialog.Block {
	width, height := dialog.Size(area)
	text := max(1, width-dialog.BorderCells-pad*2-barCells)

	var page layout
	if v.Detailed() {
		page = v.detailLines(palette, text)
	} else {
		page = v.listLines(palette, text, hover)
	}

	v.Fit(len(page.lines), height)
	v.Reveal(page.itemLine, v.Cursor)

	lines := dialog.Render(palette, width, dialog.Frame{
		Title: "Agents", Meta: v.titleInfo(palette), Parts: v.Visible(palette, page.lines, text, pad),
		Help: dialog.HelpLine(palette, v.hints(), width-dialog.BorderCells),
	})
	x, y := dialog.Place("", area, width, len(lines))

	return dialog.Block{Lines: lines, X: x, Y: y, List: v.hits(page)}
}

// Click focuses the row at index and opens its page.
func (v *View) Click(index int) {
	if v.Detailed() || index < 0 || index >= len(v.Data.Modes) {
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

	v.command(cmd)

	return None, true
}

func (v *View) current() (Mode, bool) {
	modes := v.Data.Modes
	if len(modes) == 0 {
		return Mode{}, false
	}

	if v.Detailed() {
		if at := slices.IndexFunc(modes, func(m Mode) bool { return m.Name == v.focus }); at >= 0 {
			return modes[at], true
		}
	}

	return modes[min(max(v.Cursor, 0), len(modes)-1)], true
}

func (v *View) activate() {
	m, ok := v.current()
	if !ok {
		return
	}

	v.focus = m.Name
	v.Rewind()
	v.depth.Push()
}

// layout is what the page's lines came to: the rows, and which line holds which item.
type layout struct {
	lines    []string
	itemLine []int    // line of each item
	rowAt    []string // item index of each line, "" for lines with none
}

const keyWidth = 9

// back leaves the page of a mode, and reports true on the list page, where esc closes the overlay.
func (v *View) back() (closed bool) {
	if v.depth.Back() {
		return true
	}

	v.Restart()

	return false
}

// Action is what the frontend does after a key in the overlay.
type Action int

// The actions of [View.Key].
const (
	None Action = iota
	Close
	SwitchMode
)

//nolint:gochecknoglobals // fixed hints
var (
	hintOpen   = dialog.Hint{Key: dialog.KeyEnter, Desc: "open"}
	hintMode   = dialog.Hint{Key: "m", Desc: "switch mode"}
	listHint   = []dialog.Hint{dialog.HintChoose, hintOpen, dialog.HintClose}
	scrollHint = []dialog.Hint{dialog.HintScroll, dialog.HintPages, dialog.HintBack}
)

func (v *View) command(cmd dialog.Command) {
	if v.Detailed() {
		v.scrollPage(cmd)

		return
	}

	switch cmd { //nolint:exhaustive // only the moves and select act on the list
	case dialog.CmdUp, dialog.CmdDown, dialog.CmdPageUp, dialog.CmdPageDown, dialog.CmdTop, dialog.CmdBottom:
		v.Cursor = max(dialog.Step(len(v.Data.Modes), v.Cursor, cmd), 0)
		v.Follow()
	case dialog.CmdSelect, dialog.CmdRight:
		v.activate()
	default:
	}
}
