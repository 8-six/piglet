// Package layout places Crush's panes: chat, sidebar, editor and status rows, in full and compact form.
package layout

const (
	// SidebarWidth is the sidebar's width in cells, padding included.
	SidebarWidth = 32
	// CompactWidth is the narrowest terminal that keeps the sidebar.
	CompactWidth = 120
	// CompactHeight is the shortest terminal that keeps the sidebar.
	CompactHeight = 30
	// EditorRows is the editor's default height: three text rows plus Crush's margin.
	EditorRows = 5

	statusRows = 2
	margins    = 2 // one cell on each side
	chrome     = 3 // top margin, bottom margin and the help row
	headerRows = 1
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
	Compact bool
	// Header is the one-row header, only in compact mode.
	Header  Rect
	Chat    Rect
	Sidebar Rect
	// Editor sits under the chat column only.
	Editor Rect
	// Status holds the blank row and the help row, as wide as the chat column.
	Status Rect
}

// Compute lays out a terminal of width x height cells with an editor of editorRows rows.
func Compute(width, height, editorRows int) Geometry {
	width, height, editorRows = max(0, width), max(0, height), max(0, editorRows)

	geo := Geometry{Compact: width < CompactWidth || height < CompactHeight}

	statusY := max(0, height-statusRows)
	geo.Status = Rect{X: 0, Y: statusY, W: width, H: height - statusY}

	app := Rect{X: 1, Y: 1, W: max(0, width-margins), H: max(0, height-chrome)}

	var body Rect

	if geo.Compact {
		geo.Header = Rect{X: app.X, Y: app.Y, W: app.W, H: min(headerRows, app.H)}

		gap := min(1, app.H-geo.Header.H)
		body = Rect{X: app.X, Y: geo.Header.Bottom() + gap, W: app.W, H: app.H - geo.Header.H - gap}
	} else {
		mainWidth := max(0, app.W-SidebarWidth)
		body = Rect{X: app.X, Y: app.Y, W: mainWidth, H: app.H}
		geo.Status.W = min(width, app.X+mainWidth)
		geo.Sidebar = Rect{X: app.X + mainWidth + 1, Y: app.Y, W: max(0, app.W-mainWidth-1), H: max(0, height-statusRows)}
	}

	body.W = max(0, body.W-1)

	editor := min(editorRows, body.H)
	geo.Editor = Rect{X: body.X, Y: body.Bottom() - editor, W: body.W, H: editor}
	geo.Chat = Rect{X: body.X, Y: body.Y, W: body.W, H: body.H - editor}

	if !geo.Compact {
		geo.Chat.H = max(0, geo.Chat.H-1)
	}

	return geo
}
