package ctxwindow

import (
	"slices"
	"strings"

	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/keys"
	"github.com/8-six/truffle/frontend/style"
)

// Reading reports whether an item's reading page shows.
func (v *View) Reading() bool { return v.reading != nil }

// ItemPath is the file of the item the preview's keys are on, and whether it has one.
func (v *View) ItemPath() (string, bool) {
	it, ok := v.focusedItem()
	if !ok || it.Path == "" {
		return "", false
	}

	return it.Path, true
}

// ShowItem opens the reading page of the focused item with its full text.
func (v *View) ShowItem(text string) {
	it, ok := v.focusedItem()
	if !ok || v.Reading() {
		return
	}

	v.reading = &reading{item: it, text: text}
	v.Rewind()
	v.depth.Push()
}

// ClickItem puts the preview's keys on the item at index and reports whether there is one, for the frontend to open.
func (v *View) ClickItem(index int) bool {
	if !v.Previewing() || v.Reading() || index < 0 || index >= len(v.preview()) {
		return false
	}

	v.item = index

	return true
}

// Choose focuses the category and shows its preview.
func (v *View) Choose(index int) {
	if index < 0 || index >= len(v.Data.Categories) {
		return
	}

	id := v.Data.Categories[index].ID
	if at := slices.IndexFunc(v.items(), func(it entry) bool { return it.row.ID == id }); at >= 0 {
		v.Cursor = at
	}

	v.focus, v.item, v.child = index, 0, ""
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

// ShowPruning scrolls the next Render to the Pruning section, which the Pruning command of ctrl+p asks for.
func (v *View) ShowPruning() { v.pruningOpen, v.jump = true, true }

// preview is the focused category's items.
func (v *View) preview() []Item {
	return v.previewCategory().Preview
}

// previewCategory projects a tool's sub-row onto the same preview page used by its parent category.
func (v *View) previewCategory() Category {
	if v.focus < 0 || v.focus >= len(v.Data.Categories) {
		return Category{}
	}

	cat := v.Data.Categories[v.focus]

	for _, child := range cat.Children {
		if child.Label != v.child {
			continue
		}

		items := child.Preview
		if items == nil {
			items = slices.DeleteFunc(slices.Clone(cat.Preview), func(it Item) bool { return it.Title != child.Label })
		}

		return Category{Label: child.Label, Tokens: child.Tokens, Preview: items}
	}

	return cat
}

func (v *View) focusedItem() (Item, bool) {
	items := v.preview()
	if v.item < 0 || v.item >= len(items) {
		return Item{}, false
	}

	return items[v.item], true
}

// moveItem steps the preview's keys over the items, as a list's cursor moves.
func (v *View) moveItem(cmd dialog.Command) {
	v.item = max(dialog.Step(len(v.preview()), v.item, cmd), 0)
	v.Follow()
}

// readingLines is the reading page: the item's title and size, then its whole text wrapped to the width.
func (v *View) readingLines(palette style.Palette, text int) pageLayout {
	r := v.reading

	layout := pageLayout{lines: []string{
		dialog.SectionHeader(palette, strings.ReplaceAll(r.item.Title, "\n", " "), text),
		palette.Fg(style.FgSubtle, style.Short(r.item.Tokens)+" tokens"), "",
	}}

	for line := range strings.SplitSeq(strings.TrimRight(r.text, "\n"), "\n") {
		for _, piece := range wrapRunes(strings.TrimRight(line, " \t\r"), text) {
			layout.lines = append(layout.lines, palette.Fg(style.FgBase, piece))
		}
	}

	return layout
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
	it, ok := v.current()
	if !ok {
		return
	}

	if it.pruning {
		v.pruningOpen = !v.pruningOpen

		return
	}

	if it.row.Index < 0 {
		return
	}

	cursor := v.Cursor
	v.Choose(it.row.Index)
	v.Cursor = cursor

	if it.child != nil {
		v.child = it.child.Label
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
