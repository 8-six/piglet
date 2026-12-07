package ctxwindow

import (
	"strings"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

// reading is an item's full text, shown on the reading page below the preview.
type reading struct {
	item Item
	text string
}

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

// preview is the focused category's items.
func (v *View) preview() []Item {
	if v.focus < 0 || v.focus >= len(v.Data.Categories) {
		return nil
	}

	return v.Data.Categories[v.focus].Preview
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
