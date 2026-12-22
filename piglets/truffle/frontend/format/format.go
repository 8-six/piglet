// Package format is the one place the frontend formats numbers, sizes, durations, percentages and speeds. Every screen
// calls these functions so one value reads the same everywhere.
package format

import (
	"fmt"
	"math"
	"strconv"
	"time"
)

const (
	thousand = 1000
	million  = thousand * thousand
	kibi     = 1024
)

// Tokens writes a token count with a lowercase k: 950, 12.3k, 1.2M.
func Tokens(n int) string {
	switch {
	case n >= million:
		return trimZero(fmt.Sprintf("%.1f", float64(n)/million)) + "M"
	case n >= thousand:
		return trimZero(fmt.Sprintf("%.1f", float64(n)/thousand)) + "k"
	default:
		return strconv.Itoa(n)
	}
}

func trimZero(s string) string { return stringsTrimSuffix(s, ".0") }

func stringsTrimSuffix(s, suffix string) string {
	if len(s) >= len(suffix) && s[len(s)-len(suffix):] == suffix {
		return s[:len(s)-len(suffix)]
	}

	return s
}

// Bytes writes a byte count as 306 B, 1.5 KiB or 3.2 MiB.
func Bytes(n int64) string {
	const (
		kib = kibi
		mib = kibi * kibi
		gib = kibi * kibi * kibi
	)
	switch {
	case n >= gib:
		return fmt.Sprintf("%.1f GiB", float64(n)/gib)
	case n >= mib:
		return fmt.Sprintf("%.1f MiB", float64(n)/mib)
	case n >= kib:
		return fmt.Sprintf("%.1f KiB", float64(n)/kib)
	default:
		return strconv.FormatInt(n, 10) + " B"
	}
}

// Duration writes elapsed time as <1s, 3s, 1m 20s or 2h. Negative durations read <1s.
func Duration(d time.Duration) string {
	if d < time.Second {
		return "<1s"
	}

	if d < time.Minute {
		return strconv.Itoa(int(d/time.Second)) + "s"
	}

	if d < time.Hour {
		return fmt.Sprintf("%dm %ds", int(d/time.Minute), int(d%time.Minute/time.Second))
	}

	hours := int(d / time.Hour)
	minutes := int(d % time.Hour / time.Minute)

	if minutes == 0 {
		return fmt.Sprintf("%dh", hours)
	}

	return fmt.Sprintf("%dh %dm", hours, minutes)
}

// Percent writes an integer percentage, with <1% for a positive share below one.
func Percent(p float64) string {
	if p > 0 && p < 1 {
		return "<1%"
	}

	return strconv.Itoa(int(math.Round(p))) + "%"
}

// Speed writes output speed in tokens per second, rounded to a whole number.
func Speed(tokPerSec float64) string {
	return strconv.Itoa(int(math.Round(tokPerSec))) + " tok/s"
}
