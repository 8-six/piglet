package quota

import (
	"fmt"
	"strings"
	"time"

	"github.com/8-six/pig-crush/frontend/style"
)

// creditRows are the balance and the spend the provider reported.
func (v *View) creditRows(palette style.Palette, _ int) []pageRow {
	rows := make([]pageRow, 0, 3) //nolint:mnd // credits, spend and the limit note

	if c := v.Data.Credits; c != nil {
		rows = append(rows, pageRow{text: kv(palette, "Credits", creditText(c), kvWidth)})
	}

	if s := v.Data.Spend; s != nil {
		rows = append(rows, pageRow{text: kv(palette, "Spend", spendText(s), kvWidth)})

		if s.Reached {
			rows = append(rows, pageRow{text: palette.Fg(style.Warning, style.WarningIcon+" spending limit reached")})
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

		line := palette.Fg(token, style.StatusDot) + " " + palette.Fg(style.FgBase, pad(m.Model, nameWidth))
		if m.Status != "" {
			line += " " + palette.Fg(style.FgMoreSubtle, m.Status)
		}

		if m.AvailableAt > 0 {
			line += " " + palette.Fg(style.FgMostSubtle, "until "+time.Unix(m.AvailableAt, 0).Format("Mon 15:04"))
		}

		rows = append(rows, pageRow{text: line, focusable: true})

		rows = append(rows, v.windowRows(palette, m.Windows, text, windowLabelWidth(m.Windows), focusMarkWidth, false)...)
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

		width := min(sparkMax, max(1, text-focusMarkWidth-kvWidth-len(last)-2)) //nolint:mnd // the gaps
		line := palette.Fg(style.FgMoreSubtle, pad(s.Label, kvWidth)) + " " + style.Sparkline(palette, values, width) +
			" " + palette.Fg(style.FgBase, last)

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
				parts = append(parts, f.label+" "+style.Compact(f.n))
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
