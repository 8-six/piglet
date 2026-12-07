package ctxwindow

import (
	"slices"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/keys"
)

// Choose focuses the category and shows its preview.
func (v *View) Choose(index int) {
	if index < 0 || index >= len(v.Data.Categories) {
		return
	}

	id := v.Data.Categories[index].ID
	if at := slices.IndexFunc(v.items(), func(it entry) bool { return it.row.ID == id }); at >= 0 {
		v.Cursor = at
	}

	v.focus, v.item = index, 0
	v.Rewind()
	v.depth.Push()
}

// Click opens the preview of the item at index.
func (v *View) Click(index int) {
	items := v.items()
	if v.Previewing() || index < 0 || index >= len(items) {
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

	if cmd == dialog.CmdClose || (k.Name == keys.Backspace && v.Previewing()) {
		if v.back() {
			return Close, true
		}

		return None, true
	}

	return v.command(cmd), true
}

// plain acts on a typed character: the overlay's own letters, and the reading keys every viewer has.
func (v *View) plain(text string) Action {
	switch text {
	case "q":
		if v.back() {
			return Close
		}
	case "c":
		return Copy
	case "r":
		return Refresh
	case "w":
		v.Basis = v.Basis.Toggled()
	case "z":
		v.Zoom = !v.Zoom
		v.Follow()
	case "p":
		v.previewOrBack()
	default:
		return v.command(dialog.ReadingCommand(text))
	}

	return None
}

// command moves the focus on the list page, moves over the items on the preview page, and scrolls the reading page.
func (v *View) command(cmd dialog.Command) Action {
	switch {
	case v.Reading():
		v.scrollPreview(cmd)

		return None
	case v.Previewing():
		return v.previewCommand(cmd)
	}

	switch cmd { //nolint:exhaustive // only the moves and select act on the list
	case dialog.CmdUp, dialog.CmdDown, dialog.CmdPageUp, dialog.CmdPageDown, dialog.CmdTop, dialog.CmdBottom:
		v.move(cmd)
	case dialog.CmdSelect:
		v.activate()
	default:
	}

	return None
}

// previewCommand moves the keys over the preview's items, opens the focused one on select, and scrolls by pages.
func (v *View) previewCommand(cmd dialog.Command) Action {
	switch cmd { //nolint:exhaustive // the rest do nothing on the preview
	case dialog.CmdUp, dialog.CmdDown, dialog.CmdTop, dialog.CmdBottom:
		v.moveItem(cmd)
	case dialog.CmdPageUp, dialog.CmdPageDown:
		v.scrollPreview(cmd)
	case dialog.CmdSelect:
		if _, ok := v.focusedItem(); ok {
			return OpenItem
		}
	default:
	}

	return None
}

func (v *View) move(cmd dialog.Command) {
	v.Cursor = max(dialog.Step(len(v.items()), v.Cursor, cmd), 0)
	v.Follow()
}

// scrollPreview scrolls the preview page by a move command.
func (v *View) scrollPreview(cmd dialog.Command) {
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

// previewOrBack opens the focused category or returns to the list.
func (v *View) previewOrBack() {
	if v.Previewing() {
		v.back()

		return
	}

	v.activate()
}

func (v *View) activate() {
	if it, ok := v.current(); ok && it.row.Index >= 0 {
		v.Choose(it.row.Index)
	}
}

// back leaves the reading or the preview page, and reports true on the list page, where esc closes the overlay.
func (v *View) back() (closed bool) {
	if v.depth.Back() {
		return true
	}

	if v.reading != nil {
		v.reading = nil
		v.Follow()

		return false
	}

	v.item = 0

	v.Restart()

	return false
}
