package sidebar

import (
	"fmt"
	"strings"
	"time"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

// Stats is the live file's "stats" object: output speed and cache figures of the session. Speeds are recent
// tokens-per-second samples, oldest first; the counts are token totals; EndedAt is the end of the last assistant
// message in Unix seconds.
type Stats struct {
	Speeds     []float64 `json:"speeds,omitempty"`
	Avg        float64   `json:"avg,omitempty"`
	Peak       float64   `json:"peak,omitempty"`
	Out        int       `json:"out,omitempty"`
	CacheRead  int       `json:"read,omitempty"`
	CacheWrite int       `json:"write,omitempty"`
	NewInput   int       `json:"new,omitempty"`
	EndedAt    int64     `json:"endedAt,omitempty"`
}

const (
	dash       = "—"
	barFilled  = "█"
	barEmpty   = "░"
	thinLine   = "─"
	columnGap  = 2
	columns    = 2                      // SPEED and CACHE
	minColumns = columns*10 + columnGap // narrower than this stacks SPEED above CACHE
	rounding   = 0.5
)

//nolint:gochecknoglobals // the sparkline's eight levels
var sparkLevels = []rune("▁▂▃▄▅▆▇█")

// spot is a clickable header inside the content: a line, and the cells it covers on it.
type spot struct {
	name     string
	line     int
	from, to int
}

// usageOptions is how the usage block draws.
type usageOptions struct {
	card  bool            // the card layout: everything open, no toggles
	open  map[string]bool // SPEED and CACHE titles whose details show
	hover string          // title of the header under the pointer
}

// usageRows is the usage block under the model: the context bar, then SPEED and CACHE side by side, or stacked when
// the sidebar is narrow. All three always show, with an empty track when there is no data. It also reports where the
// SPEED and CACHE headers are, relative to its first row.
func usageRows(
	p style.Palette, f fe.Footer, stats *Stats, now time.Time, width int, opt usageOptions,
) ([]string, []spot) {
	if stats == nil {
		stats = &Stats{}
	}

	var rows []string
	if opt.card {
		rows = []string{cardContext(p, f.ContextUsage, width)}
	} else {
		rows = contextRows(p, f.ContextUsage, width)
	}

	rows = append(rows, "")

	side := width >= minColumns
	colWidth := width

	if side {
		colWidth = columnWidth(width)
	}

	speed := speedBlock(p, stats, colWidth, blockState{
		open: opt.card || opt.open[titleSpeed], hover: opt.hover == titleSpeed, card: opt.card,
	})
	cache := cacheBlock(p, stats, now, colWidth, blockState{
		open: opt.card || opt.open[titleCache], hover: opt.hover == titleCache, card: opt.card,
	})

	if side {
		line := len(rows)

		return append(rows, sideBySide(speed, cache, colWidth)...),
			[]spot{{titleSpeed, line, 0, colWidth}, {titleCache, line, colWidth + columnGap, width}}
	}

	speedLine := len(rows)
	rows = append(rows, speed...)
	rows = append(rows, "")
	cacheLine := len(rows)

	return append(rows, cache...), []spot{{titleSpeed, speedLine, 0, width}, {titleCache, cacheLine, 0, width}}
}

// Titles of the usage headers that fold open.
const (
	titleSpeed = "SPEED"
	titleCache = "CACHE"
)

// contextRows is the CONTEXT header with the percentage and tokens right-aligned, and a bar of width cells.
func contextRows(p style.Palette, u fe.ContextUsage, width int) []string {
	label := p.Bold(style.Primary, "CONTEXT")
	percent, figures, fill := contextFigures(u)

	right := p.Bold(style.FgBase, percent)
	if figures != "" && width >= ansi.StringWidth("CONTEXT "+percent+" "+figures) {
		right += " " + p.Fg(style.FgMoreSubtle, figures)
	}

	gap := max(1, width-ansi.StringWidth(label)-ansi.StringWidth(right))

	return []string{label + strings.Repeat(" ", gap) + right, bar(p, fill, width)}
}

func contextFigures(u fe.ContextUsage) (percent, figures string, fill float64) {
	if u.Unknown || u.ContextWindow <= 0 {
		return dash, "", 0
	}

	return fmt.Sprintf("%d%%", int(u.Percent)), style.Compact(u.Tokens) + "/" + style.Compact(u.ContextWindow), u.Percent
}

// cardContext is the card layout's one row: CONTEXT, the bar, then percent and total right-aligned.
func cardContext(p style.Palette, u fe.ContextUsage, width int) string {
	percent, figures, fill := contextFigures(u)

	right := p.Bold(style.FgBase, percent)
	if figures != "" {
		right += " " + p.Fg(style.FgMoreSubtle, figures)
	}

	label := p.Bold(style.Primary, "CONTEXT")
	room := width - ansi.StringWidth(label) - ansi.StringWidth(right) - 2 //nolint:mnd // a gap each side of the bar

	if room < minBar {
		return label + " " + right
	}

	return label + " " + bar(p, fill, room) + " " + right
}

const minBar = 4

// bar is a full-width bar filled to percent in the accent colour over a dim track; the fill turns to the error colour
// from hotPercent.
func bar(p style.Palette, percent float64, width int) string {
	filled := min(width, max(0, int(percent/percentOf*float64(width)+rounding)))

	token := style.Primary
	if percent >= hotPercent {
		token = style.Error
	}

	return p.Fg(token, strings.Repeat(barFilled, filled)) + p.Track(strings.Repeat(barEmpty, width-filled))
}

const percentOf = 100

// blockState is how a SPEED or CACHE block draws: its details open, the pointer over its header, the card layout.
type blockState struct{ open, hover, card bool }

// head is a block's header, shifted in colour while the pointer is over it.
func head(p style.Palette, title string, st blockState) string {
	if st.hover {
		return "\x1b[1m" + p.FgHover(style.Primary, title) + "\x1b[22m"
	}

	return p.Bold(style.Primary, title)
}

func speedBlock(p style.Palette, s *Stats, width int, st blockState) []string {
	value := dash
	if n := len(s.Speeds); n > 0 {
		value = fmt.Sprintf("%.1f tok/s", s.Speeds[n-1])
	}

	rule := sparkline(p, s.Speeds, width)
	if st.card {
		rule = p.Fg(style.Primary, strings.Repeat(thinLine, width))
	}

	rows := make([]string, 0, 6) //nolint:mnd // three rows and the details
	rows = append(rows, head(p, titleSpeed, st), p.Bold(style.FgBase, ansi.Truncate(value, width, "")), rule)

	if !st.open {
		return rows
	}

	return append(rows,
		pair(p, "avg", fmt.Sprintf("%.1f", s.Avg)),
		pair(p, "peak", fmt.Sprintf("%.0f", s.Peak)),
		pair(p, "out", style.Compact(s.Out)),
	)
}

func cacheBlock(p style.Palette, s *Stats, now time.Time, width int, st blockState) []string {
	value, hit := dash, 0.0
	if total := s.CacheRead + s.NewInput; total > 0 {
		hit = float64(s.CacheRead) * percentOf / float64(total)
		value = fmt.Sprintf("%.2f%% hit", hit)
	}

	rule := bar(p, hit, width)
	if st.card {
		rule = p.Fg(style.Primary, strings.Repeat(thinLine, width))
	}

	rows := []string{head(p, titleCache, st), p.Bold(style.FgBase, ansi.Truncate(value, width, "")), rule}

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

	return append(rows,
		pair(p, "read", style.Compact(s.CacheRead)),
		pair(p, "write", style.Compact(s.CacheWrite)),
		pair(p, "new", style.Compact(s.NewInput)),
		pair(p, "idle", idle),
	)
}

func pair(p style.Palette, name, value string) string {
	return p.Fg(style.FgMoreSubtle, name) + " " + p.Fg(style.FgSubtle, value)
}

// sideBySide puts two blocks in columns, the left one padded to width cells.
func sideBySide(left, right []string, width int) []string {
	rows := make([]string, max(len(left), len(right)))

	for i := range rows {
		var l, r string
		if i < len(left) {
			l = left[i]
		}

		if i < len(right) {
			r = right[i]
		}

		pad := max(0, width-ansi.StringWidth(l))
		rows[i] = l + strings.Repeat(" ", pad+columnGap) + r
	}

	return rows
}

// sparkline is width cells: the last samples on eight levels, scaled to the largest, newest at the right, over a dim
// track that fills the cells no sample reaches.
func sparkline(p style.Palette, samples []float64, width int) string {
	if len(samples) > width {
		samples = samples[len(samples)-width:]
	}

	peak := 0.0
	for _, v := range samples {
		peak = max(peak, v)
	}

	out := make([]rune, len(samples))

	for i, v := range samples {
		level := 0
		if peak > 0 {
			level = min(len(sparkLevels)-1, int(v/peak*float64(len(sparkLevels))))
		}

		out[i] = sparkLevels[level]
	}

	return p.Track(strings.Repeat(barEmpty, width-len(out))) + p.Fg(style.Primary, string(out))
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

func columnWidth(width int) int { return (width - columnGap) / columns }
