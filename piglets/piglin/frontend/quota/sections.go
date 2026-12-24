package quota

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/states"
	"github.com/8-six/piglin/frontend/style"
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
	bar       string // the part of text that keeps its colour under the cursor
	used      float64
	focusable bool
}

// item paints the row of the item at index, given where the cursor and the pointer are.
func (r pageRow) item(palette style.Palette, width, index, cursor, hover int) string {
	if index == cursor && r.bar != "" {
		return r.underCursor(palette, width)
	}

	return dialog.HighlightRow(palette, r.text, width, index == cursor, index == hover)
}

// underCursor is the row with a bar under the cursor: the text turns bold, and the bar keeps the colour of its level.
func (r pageRow) underCursor(palette style.Palette, width int) string {
	before, after, _ := strings.Cut(ansi.Strip(r.text), ansi.Strip(r.bar))
	bar := style.BarOver(palette, r.used, ansi.StringWidth(r.bar), style.LimitToken(r.used), style.BorderStrong)
	row := palette.Fg(style.Text, " "+before) + bar + palette.Fg(style.Text, after)

	return palette.FocusRow(style.Strong(row), width+dialog.Side)
}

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
		layout.lines = states.Empty(palette, "No quota data yet",
			"Turn on a provider's fetch in the Quota settings, or install an extension that publishes it.", text)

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
				put(row.item(palette, text, next, v.Cursor, hover), next)
				next++

				continue
			}

			put(row.text, -1)
		}
	}

	if v.Data.UpdatedAt > 0 {
		put("", -1)
		put(palette.Fg(style.TextSubtle, "Read "+Elapsed(v.Data.UpdatedAt, v.Now)), -1)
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

// windowRows is one row per window: label, a bar in the limit's colour, the percent and the reset countdown.
func (v *View) windowRows(
	palette style.Palette, windows []Window, text, labelWidth, indent int, focusable bool,
) []pageRow {
	resets := 0

	for _, w := range windows {
		resets = max(resets, ansi.StringWidth(v.resetText(w)))
	}

	resetCells := 0 // the reset column and the two blanks before it, when any window has one
	if resets > 0 {
		resetCells = resets + 2 //nolint:mnd // the gap
	}

	rows := make([]pageRow, 0, len(windows))

	for _, w := range windows {
		label := palette.Fg(style.Text, pad(w.Label, labelWidth))
		percent := palette.Bold(style.LimitText(w.Used), dialog.PadLeft(strconv.Itoa(w.Percent())+"%", percentWidth))
		reset := palette.Fg(style.TextSubtle, v.resetText(w))

		// The bar takes what label, percent and reset leave.
		room := text - indent - labelWidth - 2 - percentWidth - resetCells

		line, bar := label+" "+percent, ""
		if room >= minBar {
			bar = style.Bar(palette, w.Used, room, style.LimitToken(w.Used))
			line = label + " " + bar + " " + percent
		}

		if resets > 0 && text-ansi.StringWidth(line) >= resets+2 {
			line += "  " + reset
		}

		rows = append(rows, pageRow{text: strings.Repeat(" ", indent) + line, bar: bar, used: w.Used, focusable: focusable})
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

// creditRows are the balance and the spend the provider reported.
func (v *View) creditRows(palette style.Palette, _ int) []pageRow {
	rows := make([]pageRow, 0, 3) //nolint:mnd // credits, spend and the limit note

	if c := v.Data.Credits; c != nil {
		rows = append(rows, pageRow{text: kv(palette, "Credits", creditText(c), kvWidth)})
	}

	if s := v.Data.Spend; s != nil {
		rows = append(rows, pageRow{text: kv(palette, "Spend", spendText(s), kvWidth)})

		if s.Reached {
			rows = append(rows, pageRow{text: palette.Fg(style.Warning, icon.Warning.String()+" spending limit reached")})
		}
	}

	return rows
}

// modelRows are one focusable row per model, with the model's own windows under it.
func (v *View) modelRows(palette style.Palette, text int) []pageRow {
	rows := make([]pageRow, 0, len(v.Data.Models))

	nameWidth := 0

	for _, m := range v.Data.Models {
		nameWidth = max(nameWidth, len([]rune(m.Model)))
	}

	nameWidth = min(nameWidth, text/2) //nolint:mnd // half the row for names

	for _, m := range v.Data.Models {
		token := style.Success
		if m.Status != "" && m.Status != statusAvailable {
			token = style.Warning
		}

		line := palette.Fg(token, icon.Current.String()) + " " + palette.Fg(style.Text, pad(m.Model, nameWidth))
		if m.Status != "" {
			line += " " + palette.Fg(style.TextSubtle, m.Status)
		}

		if m.AvailableAt > 0 {
			line += " " + palette.Fg(style.TextSubtle, "until "+time.Unix(m.AvailableAt, 0).Format("Mon 15:04"))
		}

		rows = append(rows, pageRow{text: line, focusable: true})

		rows = append(rows, v.windowRows(palette, m.Windows, text, windowLabelWidth(m.Windows), dialog.Side, false)...)
	}

	return rows
}

const statusAvailable = "available"

func windowLabelWidth(windows []Window) int {
	most := 0

	for _, w := range windows {
		most = max(most, len([]rune(w.Label)))
	}

	return min(most, labelMax)
}

// historyRows are one focusable row per series: its label, a sparkline of its points and the latest value.
func (v *View) historyRows(palette style.Palette, text int) []pageRow {
	rows := make([]pageRow, 0, len(v.Data.History))

	for _, s := range v.Data.History {
		values := make([]float64, len(s.Points))
		for i, p := range s.Points {
			values[i] = p.Value
		}

		last := ""
		if n := len(values); n > 0 {
			last = formatValue(values[n-1], s.Unit)
		}

		width := min(sparkMax, max(1, text-kvWidth-len(last)-2)) //nolint:mnd // the gaps
		line := palette.Fg(style.TextMuted, pad(s.Label, kvWidth)) + " " + style.Sparkline(palette, values, width) +
			" " + palette.Fg(style.Text, last)

		rows = append(rows, pageRow{text: line, focusable: true})
	}

	return rows
}

// analyticRows are the cache figures, then every other figure the provider returned.
func (v *View) analyticRows(palette style.Palette, _ int) []pageRow {
	var rows []pageRow

	keyWidth := kvWidth

	for _, m := range v.Data.Analytics {
		keyWidth = min(max(keyWidth, len([]rune(m.Label))), labelMax+kvWidth)
	}

	if c := v.Data.Cache; c != nil {
		var parts []string

		for _, f := range []struct {
			label string
			n     int
		}{{"read", c.Read}, {"write", c.Write}, {"input", c.Input}} {
			if f.n > 0 {
				parts = append(parts, f.label+" "+style.Short(f.n))
			}
		}

		if c.HitRate != nil {
			parts = append(parts, fmt.Sprintf("hit %.1f%%", *c.HitRate))
		}

		value := strings.Join(parts, " "+style.DetailSeparator+" ")
		rows = append(rows, pageRow{text: kv(palette, "Cache", value, keyWidth)})
	}

	for _, m := range v.Data.Analytics {
		rows = append(rows, pageRow{text: kv(palette, m.Label, m.Value, keyWidth)})
	}

	return rows
}

// hits names the item rows in view; the detail page has none.
func (v *View) hits(l pageLayout) *dialog.ListHit {
	if v.Detailed() {
		return nil
	}

	return v.Hits(l.rowAt)
}

func creditText(c *Credits) string {
	switch {
	case c.Unlimited:
		return "unlimited"
	case c.Balance != "" && c.Has:
		return c.Balance
	case c.Balance != "":
		return c.Balance + " (none left)"
	case c.Has:
		return "available"
	default:
		return "none"
	}
}

func spendText(s *Spend) string {
	money := func(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) + " " + s.Currency }

	var text string

	switch {
	case s.Used != nil && s.Limit != nil:
		text = money(*s.Used) + " of " + money(*s.Limit)
	case s.Used != nil:
		text = money(*s.Used)
	case s.Limit != nil:
		text = "limit " + money(*s.Limit)
	default:
		text = "no limit set"
	}

	if s.Period != "" {
		text += " per " + s.Period
	}

	return strings.TrimSpace(text)
}

func formatValue(v float64, unit string) string {
	text := strconv.FormatFloat(v, 'f', -1, 64)
	if v >= 1000 { //nolint:mnd // the compact form starts at a thousand
		text = style.Short(int(v))
	}

	return strings.TrimSpace(text + " " + unit)
}

// pad cuts s to width cells or pads it with spaces.
func pad(s string, width int) string {
	s = ansi.Truncate(s, width, style.Ellipsis)

	return s + strings.Repeat(" ", max(0, width-ansi.StringWidth(s)))
}
