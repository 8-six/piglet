package quota

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

// pageLayout is what the page's lines came to: the rows, and which line holds which item.
type pageLayout struct {
	lines    []string
	itemLine []int    // line of each item
	rowAt    []string // item index of each line, "" for lines with none
}

// pageRow is one line of a section; focusable rows are items.
type pageRow struct {
	text      string
	focusable bool
}

// noQuota is the page when the provider published no figures, in words.
const noQuota = "No quota data yet. Turn on a provider's fetch in the Crush settings, " +
	"or install an extension that publishes it."

func sectionTitle(section string) string {
	switch section {
	case SectionWindows:
		return "Plan usage"
	case SectionCredits:
		return "Credits and spend"
	case SectionModels:
		return "Models"
	case SectionHistory:
		return "History"
	default:
		return "Analytics"
	}
}

// listLines is the list page: the sections that have data, then when the figures were read.
func (v *View) listLines(palette style.Palette, text, hover int) pageLayout {
	var layout pageLayout

	if !v.Data.Usable() {
		layout.lines = dialog.Wrap(palette, style.FgMostSubtle, noQuota, text)

		return layout
	}

	items := v.items()
	v.Cursor = min(max(v.Cursor, 0), max(len(items)-1, 0))

	put := func(line string, item int) {
		if item >= 0 {
			layout.itemLine = append(layout.itemLine, len(layout.lines))
		}

		layout.lines = append(layout.lines, line)
		layout.rowAt = append(layout.rowAt, dialog.ItemID(item))
	}

	labelWidth := v.labelWidth()
	next := 0

	for i, section := range v.sections() {
		if i > 0 {
			put("", -1)
		}

		put(dialog.SectionHeader(palette, sectionTitle(section), text), -1)

		rows := v.sectionRows(palette, section, text, labelWidth)
		for _, row := range rows {
			if row.focusable {
				put(dialog.HighlightRow(palette, "  "+row.text, text, next == v.Cursor, next == hover), next)
				next++

				continue
			}

			put("  "+row.text, -1)
		}
	}

	if v.Data.UpdatedAt > 0 {
		put("", -1)
		put(palette.Fg(style.FgMostSubtle, "Read "+Elapsed(v.Data.UpdatedAt, v.Now)), -1)
	}

	return layout
}

// labelWidth is the width of the label column shared by the window rows.
func (v *View) labelWidth() int {
	most := 0

	for _, w := range v.Data.Windows {
		most = max(most, ansi.StringWidth(w.Label))
	}

	return min(most, labelMax)
}

func (v *View) sectionRows(palette style.Palette, section string, text, labelWidth int) []pageRow {
	switch section {
	case SectionWindows:
		return v.windowRows(palette, v.Data.Windows, text, labelWidth, 0, true)
	case SectionCredits:
		return v.creditRows(palette, text)
	case SectionModels:
		return v.modelRows(palette, text)
	case SectionHistory:
		return v.historyRows(palette, text)
	default:
		return v.analyticRows(palette, text)
	}
}

// windowRows is one row per window: label, a bar in the limit's colour, the percent and the reset countdown. A narrow
// overlay drops the bar, then the countdown.
func (v *View) windowRows(
	palette style.Palette, windows []Window, text, labelWidth, indent int, focusable bool,
) []pageRow {
	resets := 0

	for _, w := range windows {
		resets = max(resets, ansi.StringWidth(v.resetText(w)))
	}

	rows := make([]pageRow, 0, len(windows))

	for _, w := range windows {
		label := palette.Fg(style.FgBase, pad(w.Label, labelWidth))
		percent := palette.Bold(style.LimitToken(w.Used), dialog.PadLeft(strconv.Itoa(w.Percent())+"%", percentWidth))
		reset := palette.Fg(style.FgMoreSubtle, v.resetText(w))

		room := text - focusMarkWidth - indent - labelWidth - 2 - percentWidth - 2 - resets //nolint:mnd // the gaps

		line := label + " " + percent
		if room >= minBar {
			line = label + " " + style.Bar(palette, w.Used, room, style.LimitToken(w.Used)) + " " + percent
		}

		if resets > 0 && text-ansi.StringWidth(line) >= resets+2 {
			line += "  " + reset
		}

		rows = append(rows, pageRow{text: strings.Repeat(" ", indent) + line, focusable: focusable})
	}

	return rows
}

// resetText is "resets in 4h 17m", or "" when the provider gave no reset time.
func (v *View) resetText(w Window) string {
	left, ok := w.Left(v.Now)
	if !ok {
		return ""
	}

	return "resets in " + Countdown(left)
}
