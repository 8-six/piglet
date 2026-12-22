package style

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Scrollbar is the scrollbar of the chat and dialogs.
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

// Thumb is the thumb's start and size in the track.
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

// Cells are the bar's column, one cell per track row, or nil when nothing overflows.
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

// sparkLevels are the eight heights of a sparkline cell.
var sparkLevels = []rune(SparkLevels) //nolint:gochecknoglobals // the sparkline's eight levels

// Sparkline draws the last samples on eight levels.
func Sparkline(p Palette, samples []float64, width int) string {
	if len(samples) > width {
		samples = samples[len(samples)-width:]
	}

	peak := 0.0
	for _, v := range samples {
		peak = max(peak, v)
	}

	out := make([]rune, len(samples))

	for i, v := range samples {
		level := 0
		if peak > 0 {
			level = min(len(sparkLevels)-1, int(v/peak*float64(len(sparkLevels))))
		}

		out[i] = sparkLevels[level]
	}

	return p.Track(strings.Repeat(BarTrack, width-len(out))) + p.Fg(Primary, string(out))
}
