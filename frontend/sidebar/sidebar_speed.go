package sidebar

import (
	"fmt"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func speedBlock(p style.Palette, s *Stats, width int, st blockState) []string {
	value := dash
	if n := len(s.Speeds); n > 0 {
		value = estimate(fmt.Sprintf("%.1f", s.Speeds[n-1]), st.guess) + " tok/s"
	}

	rows := make([]string, 0, 5) //nolint:mnd // header, value and three details
	rows = append(rows, head(p, titleSpeed, st), p.Bold(style.FgBase, ansi.Truncate(value, width, "")))

	if !st.open {
		return rows
	}

	return append(
		rows,
		pair(p, "avg", fmt.Sprintf("%.1f", s.Avg)),
		pair(p, "peak", fmt.Sprintf("%.0f", s.Peak)),
		pair(p, "out", style.Compact(s.Out)),
	)
}
