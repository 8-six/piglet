package style

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	thousand = 1_000
	million  = 1_000_000
)

// Compact writes a token count the short way: 282, 27.6k, 23.9M.
func Compact(n int) string {
	switch {
	case n >= million:
		return trimZero(fmt.Sprintf("%.1f", float64(n)/million)) + "M"
	case n >= 100*thousand:
		return fmt.Sprintf("%dk", n/thousand)
	case n >= thousand:
		return trimZero(fmt.Sprintf("%.1f", float64(n)/thousand)) + "k"
	default:
		return strconv.Itoa(n)
	}
}

func trimZero(s string) string { return strings.TrimSuffix(s, ".0") }

// Short writes a token count with one decimal from a thousand up: 842, 1.1k, 127.1k, 272k, 1.2M.
func Short(n int) string {
	switch {
	case n >= million:
		return trimZero(fmt.Sprintf("%.1f", float64(n)/million)) + "M"
	case n >= thousand:
		return trimZero(fmt.Sprintf("%.1f", float64(n)/thousand)) + "k"
	default:
		return strconv.Itoa(n)
	}
}

// Percent writes a percentage: 47%, and 0.4% for a share under one.
func Percent(p float64) string {
	if p > 0 && p < 1 {
		return fmt.Sprintf("%.1f%%", p)
	}

	return fmt.Sprintf("%.0f%%", p)
}
