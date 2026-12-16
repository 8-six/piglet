// Package layout places Truffle's panes: chat, sidebar, editor and status rows, in full and compact form.
package layout

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/style"
)

// Wordmark is the product name the compact header starts with.
const Wordmark = "TRUFFLE"

const spacing = 3 // the spaces around the fill and before the details

// HeaderChrome is the cells of the compact header that are not details: the wordmark and the spaces around the fill.
const HeaderChrome = len(Wordmark) + spacing

// Header draws the compact header in width cells: the wordmark, a fill of diagonals, then the details joined by
// bullets. The details give way before the wordmark does.
func Header(palette style.Palette, width int, details []string) string {
	if width <= 0 {
		return ""
	}

	mark := palette.Bold(style.Primary, Wordmark)
	if width <= len(Wordmark)+1 {
		return ansi.Truncate(mark, width, "")
	}

	sep := " " + palette.Fg(style.FgMoreSubtle, style.Bullet) + " "
	text := ansi.Truncate(strings.Join(details, sep), max(0, width-len(Wordmark)-spacing), style.Ellipsis)
	fill := width - len(Wordmark) - spacing + 1 - ansi.StringWidth(text)

	if text == "" {
		return mark + " " + palette.Fg(style.Separator, strings.Repeat(style.Diagonal, max(0, width-len(Wordmark)-1)))
	}

	return mark + " " + palette.Fg(style.Separator, strings.Repeat(style.Diagonal, max(0, fill))) + " " + text
}

const (
	// MinChatWidth is the narrowest chat column that may share the screen with the sidebar.
	MinChatWidth = 60
	// CompactWidth is the narrowest terminal that keeps the sidebar.
	CompactWidth = 120
	// CompactHeight is the shortest terminal that keeps the sidebar.
	CompactHeight = 30
	// EditorRows is the editor's default height: three text rows and the blank row below them.
	EditorRows = 4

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

// ComputeFor is Compute with a sidebar sidebarWidth cells wide; zero keeps the compact header at any size.
func ComputeFor(width, height, editorRows, sidebarWidth int) Geometry {
	width, height, editorRows = max(0, width), max(0, height), max(0, editorRows)

	chatLeft := width - margins - sidebarWidth - 1

	tooSmall := width < CompactWidth || height < CompactHeight || chatLeft < MinChatWidth
	geo := Geometry{Compact: sidebarWidth <= 0 || tooSmall}

	statusY := max(0, height-statusRows)
	geo.Status = Rect{X: 0, Y: statusY, W: width, H: height - statusY}

	app := Rect{X: 1, Y: 1, W: max(0, width-margins), H: max(0, height-chrome)}

	var body Rect

	if geo.Compact {
		geo.Header = Rect{X: app.X, Y: app.Y, W: app.W, H: min(headerRows, app.H)}

		gap := min(1, app.H-geo.Header.H)
		body = Rect{X: app.X, Y: geo.Header.Bottom() + gap, W: app.W, H: app.H - geo.Header.H - gap}
	} else {
		mainWidth := max(0, app.W-sidebarWidth)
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

// PopupRows is the tallest the autocomplete list over the chat grows.
const PopupRows = 8

// Popup places a list of rows lines right above the editor, over the bottom of the chat and the gap, as wide as the
// editor and at most PopupRows tall; it never reaches above the top of the chat.
func Popup(geo Geometry, rows int) Rect {
	height := min(rows, PopupRows, geo.Editor.Y-geo.Chat.Y)
	if geo.Editor.W <= 0 || height <= 0 {
		return Rect{}
	}

	return Rect{X: geo.Editor.X, Y: geo.Editor.Y - height, W: geo.Editor.W, H: height}
}

// ClipPopup keeps at most PopupRows lines of an autocomplete list; when it is cut, the last line (the position counter)
// is kept and the rows before it give way.
func ClipPopup(lines []string) []string {
	if len(lines) <= PopupRows {
		return lines
	}

	return append(append([]string{}, lines[:PopupRows-1]...), lines[len(lines)-1])
}
