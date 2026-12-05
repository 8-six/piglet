package sidebar

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

const (
	none     = "None"
	minRoom  = 2 // a description or extra shorter than this is dropped
	thousand = 1_000
	million  = 1_000_000
	day      = 24 * time.Hour
)

// section draws a header, `Title ───…` to width, then a blank row and the rows; no rows read None.
func section(p, lit style.Palette, title string, width int, rows []string, state sectionState) []string {
	head := p.Fg(style.FgSubtle, ansi.Truncate(title, width, style.Ellipsis))
	if state.hover {
		head = lit.FgHover(style.FgSubtle, ansi.Truncate(title, width, style.Ellipsis))
	}

	if rest := width - ansi.StringWidth(title) - 1; rest > 0 {
		head += " " + p.Fg(style.Separator, strings.Repeat(style.SectionSeparator, rest))
	}

	if state.collapsed {
		return []string{head}
	}

	if len(rows) == 0 {
		rows = []string{p.Fg(style.FgMostSubtle, none)}
	}

	return append([]string{head, ""}, rows...)
}

// sectionState is how a header is drawn: collapsed sections show their header only, and the one under the pointer
// shifts colour.
type sectionState struct{ collapsed, hover bool }

// row is one resource line: an icon, a title, then a description and extra text that give way before the title does.
type row struct {
	icon, title, desc, extra string
	hot                      bool // the pointer is over a clickable row
}

func (r row) render(p style.Palette, width int) string {
	used := 0
	if r.icon != "" {
		used = ansi.StringWidth(r.icon) + 1
	}

	extra := r.extra
	if extra != "" {
		if width-used-ansi.StringWidth(extra)-1 < minRoom {
			extra = ""
		} else {
			used += ansi.StringWidth(extra) + 1
		}
	}

	title := ansi.Truncate(r.title, max(0, width-used), style.Ellipsis)
	parts := []string{p.Fg(style.FgSubtle, title)}

	if r.hot {
		parts = []string{p.FgHover(style.FgBase, title)}
	}

	if r.desc != "" {
		if room := width - used - ansi.StringWidth(title) - 1; room >= minRoom {
			parts = append(parts, p.Fg(style.FgMoreSubtle, ansi.Truncate(r.desc, room, style.Ellipsis)))
		}
	}

	if extra != "" {
		parts = append(parts, extra)
	}

	if r.icon != "" {
		parts = append([]string{r.icon}, parts...)
	}

	return strings.Join(parts, " ")
}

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
