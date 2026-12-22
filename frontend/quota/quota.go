// Package quota is a provider's quota and the Quota overlay that shows it.
package quota

import (
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/keys"
	"github.com/8-six/truffle/frontend/style"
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
// limits, history, cache and other figures), and a detail page for a window, a model or a history.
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

// Render draws the overlay centred in area; hover is the index of the item under the pointer, -1 for none.
func (v *View) Render(palette style.Palette, area dialog.Area, hover int) dialog.Block {
	width, height := dialog.Size(area)
	text := dialog.PaneText(width, gutter)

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

	if !v.Data.Usable() {
		hints = []dialog.Hint{dialog.HintClose}
	}

	lines := dialog.Render(palette, width, dialog.Frame{
		Title: "Quota", Meta: v.titleInfo(palette), Parts: v.Visible(palette, layout.lines, text, gutter),
		Help: dialog.HelpLine(palette, hints, width-dialog.BorderCells),
	})
	x, y := dialog.Place("", area, width, len(lines))

	return dialog.Block{Lines: lines, X: x, Y: y, List: v.hits(layout)}
}

// SummaryLines renders quota graphs and figures without focus targets for the Context overlay.
func (v *View) SummaryLines(palette style.Palette, width int) []string {
	if !v.Data.Usable() || len(v.sections()) == 0 {
		return nil
	}

	title := "Quota"
	if provider := Title(v.Data.Provider); provider != "" {
		title += " " + style.DetailSeparator + " " + provider
	}

	lines := []string{dialog.SectionHeader(palette, title, width)}
	labelWidth := v.labelWidth()

	for _, section := range v.sections() {
		lines = append(lines, palette.Fg(style.FgSubtle, sectionTitle(section)))

		for _, row := range v.sectionRows(palette, section, width, labelWidth) {
			lines = append(lines, "  "+row.text)
		}
	}

	return lines
}

// Click opens the detail page of the item at index.
func (v *View) Click(index int) {
	items := v.items()
	if v.Detailed() || index < 0 || index >= len(items) {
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

// sections are the sections drawn: those with data that the settings leave on. Windows always show.
func (v *View) sections() []string {
	all := v.Data.Sections()

	return slices.DeleteFunc(all, func(s string) bool { return s != SectionWindows && v.Hide[s] })
}

// items are the lines that take the focus, in order: every header, and the rows of the sections that are open.
func (v *View) items() []entry {
	var out []entry

	for _, s := range v.sections() {
		switch s {
		case SectionWindows:
			for i := range v.Data.Windows {
				out = append(out, entry{section: s, kind: kindWindow, index: i})
			}
		case SectionModels:
			for i := range v.Data.Models {
				out = append(out, entry{section: s, kind: kindModel, index: i})
			}
		case SectionHistory:
			for i := range v.Data.History {
				out = append(out, entry{section: s, kind: kindSeries, index: i})
			}
		default:
		}
	}

	return out
}

func (v *View) current() (entry, bool) {
	items := v.items()
	if len(items) == 0 {
		return entry{}, false
	}

	return items[min(max(v.Cursor, 0), len(items)-1)], true
}

func (v *View) activate() {
	it, ok := v.current()

	if !ok {
		return
	}

	v.focus = it
	v.Rewind()
	v.depth.Push()
}

// back leaves the detail page, and reports true on the list page, where esc closes the overlay.
func (v *View) back() (closed bool) {
	if v.depth.Back() {
		return true
	}

	v.Restart()

	return false
}
