// Package keybinds is the Keybinds overlay and the table of keys behind it.
//
// The table, [Bindings], is the one list of keys and mouse gestures the frontend documents: the overlay draws it, the
// commands overlay quotes keys from it by ID, and the tests check it covers every key of the shared keymap and every
// editor action. The package also owns the classifiers, such as [OpensModel], that tell the session whether an input
// opens an overlay.
//
// The overlay is a scrolled table in the shared frame, under category headers, with a key column in the accent colour.
package keybinds

import (
	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

const (
	viewPad     = 1 // cells between the border and the text
	viewBarCell = 1 // the scrollbar column
)

// View is the keybinds overlay: [Bindings] as a key and a description column under category headers, scrolled. The zero
// value is ready.
type View struct {
	dialog.Pane
}

// Open scrolls the overlay to the top.
func (v *View) Open() { *v = View{} }

//nolint:gochecknoglobals // fixed hints
var viewHints = []dialog.Hint{dialog.HintScroll, dialog.HintPages, dialog.HintClose}

// Render draws the overlay centred in the screen.
func (v *View) Render(palette style.Palette, columns, rows int) dialog.Block {
	width, height := dialog.Size(columns, rows)
	text := max(1, width-dialog.BorderCells-viewPad*2-viewBarCell)
	content := Lines(palette, Bindings, text)

	v.Fit(len(content), height)
	v.Scroll(0)

	parts := v.Visible(palette, content, text, viewPad)

	lines := dialog.Render(palette, width, dialog.Frame{
		Title:     "Keybinds",
		TitleInfo: dialog.ScrollInfo(palette, v.Offset(), v.Rows(), v.Total()),
		Parts:     parts,
		Help:      dialog.HelpLine(palette, viewHints, width-dialog.BorderCells),
	})
	x, y := dialog.Place("", columns, rows, width, len(lines))

	return dialog.Block{Lines: lines, X: x, Y: y}
}
