package sidebar

import (
	"fmt"
	"slices"
	"time"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/prune"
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
	dash       = style.EmDash
	barEmpty   = style.BarTrack
	columnGap  = 2
	columns    = 2                      // SPEED and CACHE
	minColumns = columns*10 + columnGap // narrower than this stacks SPEED above CACHE
)

// Titles of the usage headers that fold open.
const (
	titleSpeed = "SPEED"
	titleCache = "CACHE"
	// TitleContext is the CONTEXT header, which opens the Context overlay when clicked.
	TitleContext = "CONTEXT"
)

// spot is a clickable header inside the content: a line, and the cells it covers on it.
type spot struct {
	name     string
	line     int
	from, to int
}

// usageOptions is how the usage block draws.
type usageOptions struct {
	card  bool            // the card layout: everything open, no toggles
	guess bool            // the figures include a prediction, which shows with a "~"
	open  map[string]bool // SPEED and CACHE titles whose details show
	hover string          // title of the header under the pointer
	prune *prune.Data     // the prune report; its one line shows under the context bar when it has something
}

// usageRows is the usage block under the path: the context bar, then SPEED and CACHE side by side, or stacked when the
// sidebar is narrow. All three always show, with an empty track when there is no data. It also reports where the SPEED
// and CACHE headers are, relative to its first row.
func usageRows(
	p style.Palette, f fe.Footer, stats *Stats, now time.Time, width int, opt usageOptions,
) ([]string, []spot) {
	if stats == nil {
		stats = &Stats{}
	}

	rows, top := contextBlock(p, f, width, opt)

	rows = append(rows, "")

	// The two columns share the width exactly: the right one takes the odd cell, so both bars end where the context bar
	// ends.
	left, right := width, width

	side := width >= minColumns
	if side {
		left = (width - columnGap) / columns
		right = width - columnGap - left
	}

	speed := speedBlock(p, stats, left, blockState{
		open: opt.card || opt.open[titleSpeed], hover: opt.hover == titleSpeed, card: opt.card, guess: opt.guess,
	})
	cache := cacheBlock(p, stats, now, right, blockState{
		open: opt.card || opt.open[titleCache], hover: opt.hover == titleCache, card: opt.card,
	})

	cost := p.Fg(style.FgMostSubtle, fmt.Sprintf("$%.2f", f.UsageTotals.Cost))

	if side {
		line := len(rows)
		rows = append(rows, sideBySide(speed, cache, left)...)

		spots := slices.Concat(top, []spot{{titleSpeed, line, 0, left}, {titleCache, line, left + columnGap, width}})

		return append(rows, "", cost), spots
	}

	speedLine := len(rows)
	rows = append(rows, speed...)
	rows = append(rows, "")
	cacheLine := len(rows)
	rows = append(rows, cache...)

	spots := slices.Concat(top, []spot{{titleSpeed, speedLine, 0, width}, {titleCache, cacheLine, 0, width}})

	return append(rows, "", cost), spots
}
