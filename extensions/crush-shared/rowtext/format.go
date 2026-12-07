package rowtext

import (
	"fmt"
	"strconv"
	"time"
)

const (
	thousand    = 1_000
	million     = 1_000_000
	hoursInDay  = 24
	hoursInWeek = 7 * hoursInDay
)

// Count is a token count in Crush's short form: 950, 12.4K, 1.2M.
func Count(n int) string {
	switch {
	case n >= million:
		return fmt.Sprintf("%.1fM", float64(n)/million)
	case n >= thousand:
		return fmt.Sprintf("%.1fK", float64(n)/thousand)
	default:
		return strconv.Itoa(n)
	}
}

// Until is how long from now to a Unix-seconds time: "now", "4h", "5d".
func Until(now time.Time, unix int64) string {
	d := time.Unix(unix, 0).Sub(now)

	switch {
	case d <= 0:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes())+1)
	case d < hoursInDay*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}

	return fmt.Sprintf("%dd", int(d.Hours()/hoursInDay))
}

// Age is how long ago t was, in Crush's short form: "now", "5m", "3h", "2d", "4w".
func Age(now, t time.Time) string {
	d := now.Sub(t)

	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < hoursInDay*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d < 2*hoursInWeek*time.Hour:
		return fmt.Sprintf("%dd", int(d.Hours()/hoursInDay))
	default:
		return fmt.Sprintf("%dw", int(d.Hours()/hoursInWeek))
	}
}

// Plural is n and word, with an s after the word unless n is one.
func Plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}

	return fmt.Sprintf("%d %ss", n, word)
}
