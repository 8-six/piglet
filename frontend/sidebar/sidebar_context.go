package sidebar

import (
	"fmt"
	"strings"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/prune"
	"github.com/8-six/pig-crush/frontend/style"
)

const (
	warnPercent = 80 // Crush flags context use above this
	hotPercent  = 90
)

// contextBlock is the context bar with its header, the pruning line when there is one, and the spots that open the
// Context overlay.
func contextBlock(p style.Palette, f fe.Footer, width int, opt usageOptions) ([]string, []spot) {
	var rows []string
	if opt.card {
		rows = []string{cardContext(p, f.ContextUsage, width, opt.hover, opt.guess)}
	} else {
		rows = contextRows(p, f.ContextUsage, width, opt.hover, opt.guess)
	}

	top := []spot{{TitleContext, 0, 0, width}}

	if !opt.card { // the bar under the header opens the overlay too
		top = append(top, spot{TitleContext, 1, 0, width})
	}

	if opt.prune != nil && opt.prune.Shown() {
		top = append(top, spot{TitleContext, len(rows), 0, width})
		rows = append(rows, pruneRow(p, *opt.prune, width))
	}

	return rows, top
}

// contextLabel is the CONTEXT title, lit while hover, the title under the pointer, is it.
func contextLabel(p style.Palette, hover string) string {
	if hover == TitleContext {
		return "\x1b[1m" + p.FgHover(style.Primary, TitleContext) + "\x1b[22m"
	}

	return p.Bold(style.Primary, TitleContext)
}

// contextRows is the CONTEXT header with the percentage and tokens right-aligned, and a bar of width cells.
func contextRows(p style.Palette, u fe.ContextUsage, width int, hover string, guess bool) []string {
	label := contextLabel(p, hover)
	percent, figures, fill := contextFigures(u, guess)

	right := p.Bold(style.FgBase, percent)
	if u.Percent > warnPercent {
		right = p.Fg(style.Warning, style.WarningIcon) + " " + right
	}

	if figures != "" && width >= ansi.StringWidth("CONTEXT "+percent+" "+figures) {
		right += " " + p.Fg(style.FgMoreSubtle, figures)
	}

	gap := max(1, width-ansi.StringWidth(label)-ansi.StringWidth(right))

	return []string{label + strings.Repeat(" ", gap) + right, bar(p, fill, width)}
}

func contextFigures(u fe.ContextUsage, guess bool) (percent, figures string, fill float64) {
	if u.Unknown || u.ContextWindow <= 0 {
		return dash, "", 0
	}

	return estimate(fmt.Sprintf("%d%%", int(u.Percent)), guess),
		estimate(style.Compact(u.Tokens), guess) + "/" + style.Compact(u.ContextWindow), u.Percent
}

// cardContext is the card layout's one row: CONTEXT, the bar, then percent and total right-aligned.
func cardContext(p style.Palette, u fe.ContextUsage, width int, hover string, guess bool) string {
	percent, figures, fill := contextFigures(u, guess)

	right := p.Bold(style.FgBase, percent)
	if figures != "" {
		right += " " + p.Fg(style.FgMoreSubtle, figures)
	}

	label := contextLabel(p, hover)
	room := width - ansi.StringWidth(label) - ansi.StringWidth(right) - 2 //nolint:mnd // a gap each side of the bar

	if room < minBar {
		return label + " " + right
	}

	return label + " " + bar(p, fill, room) + " " + right
}

const minBar = 4

// pruneRow is the compact pruning line under the context bar, dim, or in the warning colour while pruning is paused.
func pruneRow(p style.Palette, d prune.Data, width int) string {
	token := style.FgMostSubtle
	if d.Paused {
		token = style.Warning
	}

	return p.Fg(token, ansi.Truncate(d.Brief(), width, style.Ellipsis))
}

// bar is a full-width bar filled to percent in the accent colour over a dim track; the fill turns to the error colour
// from hotPercent.
func bar(p style.Palette, percent float64, width int) string {
	token := style.Primary
	if percent >= hotPercent {
		token = style.Error
	}

	return style.Bar(p, percent, width, token)
}
