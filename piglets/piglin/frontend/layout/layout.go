// Package layout places the chat and the editor box at the bottom of the terminal.
package layout

const (
	// EditorRows is the least height of a dialog in the composer's place.
	EditorRows = 4

	// Compact is the width under which the screen is one narrow column.
	Compact = 60

	// Short is the height under which the composer gives up its spare rows.
	Short = 20

	// MinWidth is the narrowest terminal the screen fits in.
	MinWidth = 40
	// MinHeight is the shortest one.
	MinHeight = 10
)

// Rect is a block of cells; X and Y count from the top-left corner of the terminal.
type Rect struct {
	X, Y, W, H int
}

// Right is the column after the last one of r.
func (r Rect) Right() int { return r.X + r.W }

// Bottom is the row after the last one of r.
func (r Rect) Bottom() int { return r.Y + r.H }

// Geometry is where each pane goes. A pane that does not fit has a zero width or height, never a negative one.
type Geometry struct {
	Chat Rect
	// Editor is the area under the chat that the box and the editor inside it share.
	Editor Rect
}

// Compute places the chat above an editor area at the bottom of a terminal width by height cells.
func Compute(width, height, editorRows int) Geometry {
	width, height, editorRows = max(0, width), max(0, height), max(0, editorRows)

	var geo Geometry

	margin := 2
	if width < Compact {
		margin = 1
	}

	body := Rect{X: margin, Y: 1, W: max(0, width-2*margin), H: max(0, height-1)}
	editor := min(editorRows, body.H)
	geo.Editor = Rect{X: body.X, Y: body.Bottom() - editor, W: body.W, H: editor}
	geo.Chat = Rect{X: body.X, Y: body.Y, W: body.W, H: body.H - editor}

	return geo
}

// PopupRows is the tallest the autocomplete list over the chat grows.
const PopupRows = 8

// Popup places a framed list above the editor, its two borders counted in.
func Popup(geo Geometry, rows int) Rect {
	const borders = 2

	top := geo.Editor.Y

	height := min(min(rows, PopupRows)+borders, top-geo.Chat.Y)
	if geo.Editor.W <= 0 || height <= borders {
		return Rect{}
	}

	return Rect{X: geo.Editor.X, Y: top - height, W: geo.Editor.W, H: height}
}
