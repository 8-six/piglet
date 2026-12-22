package pigquota

import (
	"fmt"
	"time"

	"github.com/8-six/truffle/extensions/pig-kit/rowtext"

	"github.com/8-six/truffle/extensions/pig-quota/providers"
)

// noData is the report of a session with no figures, and says how to get them.
const noData = "No plan usage yet. Turn a provider's fetch on in its settings."

// reportRows draws every quota: a heading for each provider, its windows, balance, model limits and other figures.
func reportRows(p rowtext.Paint, quotas []providers.Quota, now time.Time, width int) []string {
	if len(quotas) == 0 {
		return []string{p.Do(rowtext.TokenMuted, noData)}
	}

	var rows []string

	for i, q := range quotas {
		if i > 0 {
			rows = append(rows, "")
		}

		rows = append(rows, providerRows(p, q, now, width)...)
	}

	return rows
}

// providerRows draws one provider's quota under its heading.
func providerRows(p rowtext.Paint, q providers.Quota, now time.Time, width int) []string {
	title := q.Provider
	if q.Plan != "" {
		title += " " + rowtext.GlyphSeparator + " " + q.Plan
	}

	rows := []string{rowtext.Heading(p, title, width)}
	pair := func(label, value string) {
		rows = append(rows, rowtext.Pair(p.Do(rowtext.TokenMuted, label), p.Do(rowtext.TokenText, value), width))
	}

	for _, w := range q.Windows {
		pair(w.Label, windowText(w, now))
	}

	if q.Credits != nil && q.Credits.Balance != "" {
		pair("Credits", q.Credits.Balance)
	}

	for _, m := range q.Models {
		for _, w := range m.Windows {
			pair(m.Model+" "+w.Label, windowText(w, now))
		}
	}

	for _, metric := range q.Analytics {
		pair(metric.Label, metric.Value)
	}

	return rows
}

func windowText(w providers.Window, now time.Time) string {
	text := fmt.Sprintf("%.0f%%", w.Used)
	if w.ResetsAt > 0 {
		text += " " + rowtext.GlyphSeparator + " " + rowtext.Until(now, w.ResetsAt)
	}

	return text
}
