// Package dialog draws Crush's dialog chrome: a rounded frame in the theme's primary colour, a title with a diagonal
// fill, list rows and a help line, for PiG's selector, settings and overlay nodes.
package dialog

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

const (
	// MaxWidth is the widest standard dialog, border included.
	MaxWidth = 70
	// MaxHeight is the tallest standard dialog, border included.
	MaxHeight = 20

	// BorderCells is the cells the frame's border takes across or down: one on each side.
	BorderCells = 2
	// FrameTop is the rows above a titled frame's body: the top border, the title and a blank row.
	FrameTop = 3

	halves   = 2 // centring divides the free room by this
	padCells = 2 // one cell of padding on each side of a title, row or help line
)

// Area is the column dialogs draw in: its left cell X, its width W, and the terminal rows Rows they centre against.
type Area struct {
	X, W, Rows int
}

// Frame is the content of one dialog; every part is already painted and no wider than the inner width.
type Frame struct {
	Title string
	// TitleInfo sits right of the title, such as the tab radios; it is dropped when it does not fit.
	TitleInfo string
	Parts     []string
	Help      string
}

// TitleLine is the title, a space and the diagonal fill up to width cells, the fill running from primary to secondary.
// A title wider than width is cut with an ellipsis and has no fill.
func TitleLine(palette style.Palette, title string, width int) string {
	if ansi.StringWidth(title) > width {
		return ansi.Truncate(title, width, style.Ellipsis)
	}

	fill := width - ansi.StringWidth(title) - 1
	if fill <= 0 {
		return title
	}

	return title + " " + palette.Gradient(style.Primary, style.Secondary, strings.Repeat(style.Diagonal, fill))
}

// Render draws f in a frame width cells wide, border included, and returns its rows.
func Render(palette style.Palette, width int, f Frame) []string {
	inner := max(0, width-BorderCells)

	var body []string

	if f.Title != "" {
		body = append(body, titleRow(palette, f, inner), "")
	}

	for i, part := range f.Parts {
		if i == 0 && f.Title != "" {
			part = strings.TrimPrefix(part, "\n")
			if part == "" && len(f.Parts) > 1 {
				continue
			}
		}

		body = append(body, strings.Split(part, "\n")...)
	}

	if f.Help != "" {
		body = append(body, f.Help)
	}

	edge := func(s string) string { return palette.Fg(style.Primary, s) }
	out := make([]string, 0, len(body)+BorderCells)
	out = append(out, edge(style.FrameTopLeft+strings.Repeat(style.FrameHorizontal, inner)+style.FrameTopRight))

	for _, row := range body {
		out = append(out, edge(style.FrameVertical)+PadTo(row, inner)+edge(style.FrameVertical))
	}

	return append(out, edge(style.FrameBottomLeft+strings.Repeat(style.FrameHorizontal, inner)+style.FrameBottomRight))
}

// titleRow pads the title by one cell on each side, as Crush does.
func titleRow(palette style.Palette, f Frame, inner int) string {
	room := max(0, inner-padCells)
	info := f.TitleInfo

	if info != "" && ansi.StringWidth(f.Title)+1+ansi.StringWidth(info) > room {
		info = ""
	}

	title := palette.Fg(style.Primary, f.Title)

	return " " + TitleLine(palette, title, max(0, room-ansi.StringWidth(info))) + info + " "
}

// PadTo cuts or pads row to exactly width cells.
func PadTo(row string, width int) string {
	if w := ansi.StringWidth(row); w > width {
		return ansi.Truncate(row, width, "")
	} else if w < width {
		return row + strings.Repeat(" ", width-w)
	}

	return row
}

// Place is the top-left cell of a w x h block set in area at anchor, one of Pi's overlay anchors; anything else
// centres it. Across, the block stays inside the area's column; down, it centres against the terminal rows.
func Place(anchor string, area Area, w, h int) (x, y int) {
	x, y = area.X+max(0, (area.W-w)/halves), max(0, (area.Rows-h)/halves)

	if strings.HasPrefix(anchor, "top") {
		y = 0
	} else if strings.HasPrefix(anchor, "bottom") {
		y = max(0, area.Rows-h)
	}

	if strings.HasSuffix(anchor, "left") {
		x = area.X
	} else if strings.HasSuffix(anchor, "right") {
		x = area.X + max(0, area.W-w)
	}

	return x, y
}
