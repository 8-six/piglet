// Package format formats numbers, durations and percentages.
package format

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

const (
	thousand = 1000
	million  = thousand * thousand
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

func trimZero(s string) string { return strings.TrimSuffix(s, ".0") }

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
