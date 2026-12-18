// Package layout places Truffle's panes: the chat, the box around the editor and the help row under it.
package layout

const (
	// EditorRows is the editor's default height: three text rows and the blank row below them.
	EditorRows = 4

	statusRows = 2
	margins    = 2 // one cell on each side
	chrome     = 3 // top margin, bottom margin and the help row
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
	// Status holds the blank row and the help row.
	Status Rect
}

// Compute places the chat above an editor area editorRows tall, with the help row under it, in a terminal width by
// height cells.
func Compute(width, height, editorRows int) Geometry {
	width, height, editorRows = max(0, width), max(0, height), max(0, editorRows)

	var geo Geometry

	statusY := max(0, height-statusRows)
	geo.Status = Rect{X: 0, Y: statusY, W: width, H: height - statusY}

	body := Rect{X: 1, Y: 1, W: max(0, width-margins-1), H: max(0, height-chrome)}
	editor := min(editorRows, body.H)
	geo.Editor = Rect{X: body.X, Y: body.Bottom() - editor, W: body.W, H: editor}
	geo.Chat = Rect{X: body.X, Y: body.Y, W: body.W, H: body.H - editor}

	return geo
}

// PopupRows is the tallest the autocomplete list over the chat grows.
const PopupRows = 8

// Popup places a list of rows lines right above the editor, over the bottom of the chat and the gap, as wide as the
// editor and at most PopupRows tall; it never reaches above the top of the chat.
func Popup(geo Geometry, rows int) Rect {
	top := geo.Editor.Y

	height := min(rows, PopupRows, top-geo.Chat.Y)
	if geo.Editor.W <= 0 || height <= 0 {
		return Rect{}
	}

	return Rect{X: geo.Editor.X, Y: top - height, W: geo.Editor.W, H: height}
}

// ClipPopup keeps at most PopupRows lines of an autocomplete list; when it is cut, the last line (the position counter)
// is kept and the rows before it give way.
func ClipPopup(lines []string) []string {
	if len(lines) <= PopupRows {
		return lines
	}

	return append(append([]string{}, lines[:PopupRows-1]...), lines[len(lines)-1])
}
