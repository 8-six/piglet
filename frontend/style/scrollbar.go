package style

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Scrollbar is the one scrollbar of the chat, the sidebar and every dialog: a window of View rows over Total rows,
// scrolled to Offset, drawn in a track of Track rows (View when zero).
type Scrollbar struct {
	Total, View, Offset int
	Track               int
}

const (
	quietThumbShare = 30 // how far the resting thumb is from the background toward the subtle text, in percent
	quietTrackShare = 14
	activeThumb     = 62
)

// Visible reports whether the content overflows the window, so a bar is needed.
func (b Scrollbar) Visible() bool { return b.View > 0 && b.Total > b.View && b.track() > 0 }

// Thumb is where the thumb starts in the track and how tall it is: proportional to the window, at least one row, and
// always inside the track, with the last offset reaching the bottom.
func (b Scrollbar) Thumb() (start, size int) {
	if !b.Visible() {
		return 0, 0
	}

	track := b.track()
	size = min(track, max(1, track*b.View/b.Total))
	room, limit := track-size, b.Total-b.View
	offset := min(max(b.Offset, 0), limit)

	if room > 0 {
		start = min(room, (offset*room+limit/2)/limit)
	}

	return start, size
}

// Cells are the bar's column, one cell per track row, or nil when nothing overflows. At rest the track is blank and the
// thumb a thin line a shade off the background; active (hovered or being scrolled) it shows the track and a brighter
// thumb.
func (b Scrollbar) Cells(p Palette, active bool) []string {
	if !b.Visible() {
		return nil
	}

	start, size := b.Thumb()
	cells := make([]string, b.track())

	for i := range cells {
		switch {
		case i >= start && i < start+size && active:
			cells[i] = p.quiet(activeThumb, ScrollbarThumb)
		case i >= start && i < start+size:
			cells[i] = p.quiet(quietThumbShare, ScrollbarThumb)
		case active:
			cells[i] = p.quiet(quietTrackShare, ScrollbarTrack)
		default:
			cells[i] = " "
		}
	}

	return cells
}

// quiet paints s a share percent of the way from the background to the subtle text; a palette without colours paints it
// dim.
func (p Palette) quiet(share int, s string) string {
	if _, ok := p.rgb(BgBase); !ok {
		return "\x1b[2m" + s + "\x1b[22m"
	}

	return p.Mix(BgBase, FgSubtle, share, s)
}

// Append joins a cell to the right of row, padding the row to width cells first so the bar always sits in one column.
func (b Scrollbar) Append(row string, width int, cell string) string {
	pad := max(0, width-ansi.StringWidth(row))

	return row + strings.Repeat(" ", pad) + "\x1b[0m" + cell
}

func (b Scrollbar) track() int {
	if b.Track > 0 {
		return b.Track
	}

	return b.View
}
