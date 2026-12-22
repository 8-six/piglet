package providers

import (
	"fmt"
	"time"
)

const (
	// Hour is the length of an hour in seconds for provider windows.
	Hour int64 = 3600
	// Day is the length of a day in seconds for provider windows.
	Day = 24 * Hour
	// Week is the length of a week in seconds for provider windows.
	Week = 7 * Day
)

// WindowLabel names a window by its length, or returns fallback when the length is unknown.
func WindowLabel(seconds int64, fallback string) string {
	if seconds <= 0 {
		return fallback
	}

	hour := int64(time.Hour / time.Second)
	minute := int64(time.Minute / time.Second)
	hours := seconds / hour

	switch {
	case seconds == hoursPerDay*week*hour:
		return "Weekly"
	case hours >= twoDays && seconds%(hoursPerDay*hour) == 0:
		return fmt.Sprintf("%dd", hours/hoursPerDay)
	case seconds%hour == 0:
		return fmt.Sprintf("%dh", hours)
	case seconds%minute == 0:
		return fmt.Sprintf("%dm", seconds/minute)
	default:
		return fmt.Sprintf("%ds", seconds)
	}
}

const (
	hoursPerDay = 24
	week        = 7
	twoDays     = 48
)

// ResetAt returns the absolute reset time, or now plus the remaining seconds, or 0 when unknown.
func ResetAt(absolute, after int64, now time.Time) int64 {
	switch {
	case absolute > 0:
		return absolute
	case after > 0:
		return now.Unix() + after
	default:
		return 0
	}
}

// Percent holds a provider's percentage to 0..100.
func Percent(used float64) float64 { return min(max(used, 0), 100) } //nolint:mnd // a percentage

// UsedPercent is used as a percent of limit, or 0 when limit is not positive.
func UsedPercent(used, limit float64) float64 {
	if limit <= 0 {
		return 0
	}

	return Percent(used / limit * 100) //nolint:mnd // a percentage
}
