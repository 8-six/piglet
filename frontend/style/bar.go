package style

import "strings"

// Percent thresholds at which a limit turns to the warning and the error colour; Crush flags context use above 80.
const (
	WarnPercent = 80
	HotPercent  = 90
)

// LimitToken is the colour of a limit that is percent used: calm until it nears the limit.
func LimitToken(percent float64) Token {
	switch {
	case percent >= HotPercent:
		return Error
	case percent >= WarnPercent:
		return Warning
	default:
		return Success
	}
}

// Bar is width cells filled to percent in the token's colour over a dim track.
func Bar(p Palette, percent float64, width int, token Token) string {
	filled := min(width, max(0, int(percent/percentOf*float64(width)+rounding)))

	return p.Fg(token, strings.Repeat(BarFill, filled)) + p.Track(strings.Repeat(BarTrack, width-filled))
}

const (
	percentOf = 100
	rounding  = 0.5
)
