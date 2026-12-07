package sidebar

import (
	"fmt"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func cacheBlock(p style.Palette, s *Stats, now time.Time, width int, st blockState) []string {
	value := dash

	if total := s.CacheRead + s.NewInput; total > 0 {
		hit := float64(s.CacheRead) * percentOf / float64(total)
		value = fmt.Sprintf("%.2f%% hit", hit)
	}

	rows := []string{head(p, titleCache, st), p.Bold(style.FgBase, ansi.Truncate(value, width, ""))}

	if !st.open {
		return rows
	}

	idle := dash
	if s.EndedAt > 0 {
		idle = idleText(now.Sub(time.Unix(s.EndedAt, 0)))
	}

	if st.card {
		return append(rows, pair(p, "read", style.Compact(s.CacheRead)), pair(p, "new", style.Compact(s.NewInput)))
	}

	return append(
		rows,
		pair(p, "read", style.Compact(s.CacheRead)),
		pair(p, "write", style.Compact(s.CacheWrite)),
		pair(p, "new", style.Compact(s.NewInput)),
		pair(p, "idle", idle),
	)
}

// idleText is the time since the last turn ended: 30s, 1m, 3h, 2d.
func idleText(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", max(0, int(d.Seconds())))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < day:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d/day))
	}
}
