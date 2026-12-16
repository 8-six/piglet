package crush

import (
	"fmt"

	"github.com/8-six/pig-crush/extensions/crush-shared/rowtext"
)

// costFileOf is the /cost screen's data from the report's totals and rates.
func costFileOf(r report) *costFile {
	return &costFile{
		Input: r.Totals.Input, Output: r.Totals.Output, CacheRead: r.Totals.CacheRead,
		CacheWrite: r.Totals.CacheWrite, Messages: r.Totals.Messages,
		InputRate: r.Rates.Input, OutputRate: r.Rates.Output,
		CacheReadRate: r.Rates.CacheRead, CacheWriteRate: r.Rates.CacheWrite,
	}
}

// costRows is the /cost screen: tokens, price and cost by kind.
func costRows(p rowtext.Paint, r report, width int) []string {
	rows := []string{rowtext.Heading(p, "Tokens and cost", width)}

	kinds := []struct {
		label  string
		tokens int
		rate   float64
	}{
		{"Input", r.Totals.Input, r.Rates.Input},
		{"Output", r.Totals.Output, r.Rates.Output},
		{"Cache read", r.Totals.CacheRead, r.Rates.CacheRead},
		{"Cache write", r.Totals.CacheWrite, r.Rates.CacheWrite},
	}

	for _, k := range kinds {
		right := rowtext.Count(k.tokens)
		if r.priced() {
			right = fmt.Sprintf("%s %s $%.2f/M = $%.2f", right, rowtext.GlyphTimes, k.rate, float64(k.tokens)*k.rate/perMillion)
		}

		rows = append(rows, rowtext.Pair(p.Do(rowtext.TokenMuted, k.label), p.Do(rowtext.TokenText, right), width))
	}

	rows = append(rows, "", rowtext.Pair(p.Do(rowtext.TokenText, "Total"), costText(p, r), width), "",
		p.Do(rowtext.TokenDim, fmt.Sprintf("%d assistant messages on this branch.", r.Totals.Messages)))

	if !r.priced() {
		rows = append(rows, p.Do(rowtext.TokenDim, "The model has no per-token price (billed by plan)."))
	}

	return rows
}

// costText is the session's cost in dollars, or "by plan" for a model without a per-token price.
func costText(p rowtext.Paint, r report) string {
	if !r.priced() {
		return p.Do(rowtext.TokenMuted, "by plan")
	}

	return p.Do(rowtext.TokenAccent, fmt.Sprintf("$%.2f", r.cost()))
}
