package style

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Swatch is one "■" per colour, each in its own "#rrggbb" (a colour that does not parse is skipped), for showing
// another theme's palette; the colours come from data, not from the active theme.
func Swatch(hexes []string) string {
	var b strings.Builder

	for _, hex := range hexes {
		var r, g, bl int

		_, err := fmt.Sscanf(hex, "#%02x%02x%02x", &r, &g, &bl)
		if err != nil {
			continue
		}

		fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm"+SwatchCell+"\x1b[39m", r, g, bl)
	}

	return b.String()
}

// Scrollbar is the one scrollbar of the chat and every dialog: a window of View rows over Total rows,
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

// Sparkline is width cells: the last samples on eight levels, scaled to the largest, newest at the right, over a dim
// track that fills the cells no sample reaches.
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
