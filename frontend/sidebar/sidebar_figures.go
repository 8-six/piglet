package sidebar

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// tokens abbreviates a token count: 950, 24.5K, 3M.
func tokens(n int) string {
	var text string

	switch {
	case n >= million:
		text = fmt.Sprintf("%.1fM", float64(n)/million)
	case n >= thousand:
		text = fmt.Sprintf("%.1fK", float64(n)/thousand)
	default:
		return strconv.Itoa(n)
	}

	return strings.Replace(strings.Replace(text, ".0K", "K", 1), ".0M", "M", 1)
}

// until abbreviates the time left until a Unix-second deadline: 4d, 3h, 12m; "" when it is past or unknown.
func until(deadline int64, now time.Time) string {
	if deadline <= 0 {
		return ""
	}

	left := time.Unix(deadline, 0).Sub(now)

	switch {
	case left >= 2*day:
		return fmt.Sprintf("%dd", int(left/day))
	case left >= time.Hour:
		return fmt.Sprintf("%dh", int(left.Hours()))
	case left >= time.Minute:
		return fmt.Sprintf("%dm", int(left.Minutes()))
	default:
		return ""
	}
}
