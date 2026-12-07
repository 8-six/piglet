package checkpoints

import (
	"fmt"
	"strconv"
	"time"
)

// Plural is "1 file" or "2 files".
func Plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}

	return strconv.Itoa(n) + " " + noun + "s"
}

const kibi = 1024

// Size is a byte count as 512 B, 1.5 KiB or 3.2 MiB.
func Size(n int64) string {
	switch {
	case n >= kibi*kibi:
		return fmt.Sprintf("%.1f MiB", float64(n)/(kibi*kibi))
	case n >= kibi:
		return fmt.Sprintf("%.1f KiB", float64(n)/kibi)
	default:
		return strconv.FormatInt(n, 10) + " B"
	}
}

// Age is the time since ms (Unix milliseconds) as "now", "42s", "3m", "2h" or "5d"; "" for an unknown time.
func Age(ms int64, now time.Time) string {
	if ms <= 0 {
		return ""
	}

	d := max(now.Sub(time.UnixMilli(ms)), 0)

	switch {
	case d < 10*time.Second:
		return "now"
	case d < time.Minute:
		return strconv.Itoa(int(d/time.Second)) + "s"
	case d < time.Hour:
		return strconv.Itoa(int(d/time.Minute)) + "m"
	case d < 48*time.Hour:
		return strconv.Itoa(int(d/time.Hour)) + "h"
	default:
		return strconv.Itoa(int(d/(24*time.Hour))) + "d" //nolint:mnd // a day
	}
}

// Clock is ms as a local date and time, "2026-12-06 14:03:09"; "" for an unknown time.
func Clock(ms int64) string {
	if ms <= 0 {
		return ""
	}

	return time.UnixMilli(ms).Format(time.DateTime)
}
