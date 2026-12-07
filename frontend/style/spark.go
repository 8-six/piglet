package style

import "strings"

// sparkLevels are the eight heights of a sparkline cell.
//
//nolint:gochecknoglobals // the sparkline's eight levels
var sparkLevels = []rune(SparkLevels)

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
