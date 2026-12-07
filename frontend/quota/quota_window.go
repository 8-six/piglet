package quota

import (
	"fmt"
	"math"
	"time"
)

// Percent is the window's used percent rounded and held to 0..100.
func (w Window) Percent() int { return int(math.Round(min(max(w.Used, 0), percentOf))) }

const percentOf = 100

// Left is the time until the window resets, never negative; ok is false when the reset time is unknown.
func (w Window) Left(now time.Time) (left time.Duration, ok bool) {
	if w.ResetsAt <= 0 {
		return 0, false
	}

	return max(0, time.Unix(w.ResetsAt, 0).Sub(now)), true
}

const day = 24 * time.Hour

// Short abbreviates a duration to its largest unit: 4d, 3h, 12m; "" under a minute.
func Short(d time.Duration) string {
	switch {
	case d >= 2*day:
		return fmt.Sprintf("%dd", int(d/day))
	case d >= time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d >= time.Minute:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	default:
		return ""
	}
}

// Countdown is a duration to its two largest units for the overlay: 2d 4h, 4h 17m, 12m, "now" under a minute.
func Countdown(d time.Duration) string {
	switch {
	case d >= day:
		return fmt.Sprintf("%dd %dh", int(d/day), int((d % day).Hours()))
	case d >= time.Hour:
		return fmt.Sprintf("%dh %dm", int(d.Hours()), int((d % time.Hour).Minutes()))
	case d >= time.Minute:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	default:
		return "now"
	}
}

// Elapsed is how long ago at was, to the largest unit: "5m ago", "2h ago"; "just now" under a minute.
func Elapsed(at int64, now time.Time) string {
	if at <= 0 {
		return ""
	}

	short := Short(max(0, now.Sub(time.Unix(at, 0))))
	if short == "" {
		return "just now"
	}

	return short + " ago"
}
