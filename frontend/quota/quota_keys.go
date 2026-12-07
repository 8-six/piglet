package quota

import (
	"slices"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/keys"
)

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

func (v *View) plain(text string) Action {
	switch text {
	case "q":
		if v.back() {
			return Close
		}
	case "c":
		return Copy
	default:
		v.command(dialog.ReadingCommand(text))
	}

	return None
}

func (v *View) command(cmd dialog.Command) {
	if v.Detailed() {
		v.scrollDetail(cmd)

		return
	}

	switch cmd { //nolint:exhaustive // only the moves and select act on the list
	case dialog.CmdUp, dialog.CmdDown, dialog.CmdPageUp, dialog.CmdPageDown, dialog.CmdTop, dialog.CmdBottom:
		v.Cursor = max(dialog.Step(len(v.items()), v.Cursor, cmd), 0)
		v.Follow()
	case dialog.CmdSelect:
		v.activate()
	default:
	}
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
	default:
	}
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
