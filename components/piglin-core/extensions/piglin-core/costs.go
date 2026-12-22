package piglincore

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
	"github.com/8-six/piglin/extensions/pig-kit/sessionlog"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/piglin-core/internal/stats"
)

// costFileOf is the /cost screen's data from the report's totals and rates.
func costFileOf(r report) *costFile {
	return &costFile{
		Input: r.Totals.Input, Output: r.Totals.Output, CacheRead: r.Totals.CacheRead, CacheWrite: r.Totals.CacheWrite,
		Messages: r.Totals.Messages, InputRate: r.Rates.Input, OutputRate: r.Rates.Output,
		CacheReadRate: r.Rates.CacheRead, CacheWriteRate: r.Rates.CacheWrite, Extra: r.Extra,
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
		if r.Rates != (rates{}) {
			right = fmt.Sprintf("%s %s $%.2f/M = $%.2f", right, rowtext.GlyphTimes, k.rate, float64(k.tokens)*k.rate/perMillion)
		}

		rows = append(rows, rowtext.Pair(p.Do(rowtext.TokenMuted, k.label), p.Do(rowtext.TokenText, right), width))
	}

	for _, e := range r.Extra {
		rows = append(rows, rowtext.Pair(p.Do(rowtext.TokenMuted, extraLabel(e.Kind)),
			p.Do(rowtext.TokenText, extraText(e)), width))
	}

	rows = append(rows, "", rowtext.Pair(p.Do(rowtext.TokenText, "Total"), costText(p, r), width), "",
		p.Do(rowtext.TokenDim, fmt.Sprintf("%d assistant messages on this branch.", r.Totals.Messages)))

	if r.Rates == (rates{}) {
		rows = append(rows, p.Do(rowtext.TokenDim, "The model has no per-token price (billed by plan)."))
	}

	return rows
}

// extraLabel names a usage kind on the /cost screen: "subagent" reads "Subagents".
func extraLabel(kind string) string {
	if kind == "" {
		return kind
	}

	return strings.ToUpper(kind[:1]) + kind[1:] + "s"
}

// extraText is a usage kind's calls, tokens and, when priced, cost.
func extraText(e stats.Extra) string {
	text := rowtext.Plural(e.Calls, "call") + " " + rowtext.GlyphSeparator + " " + rowtext.Count(e.Tokens) + " tokens"
	if e.Cost > 0 {
		text += fmt.Sprintf(" = $%.2f", e.Cost)
	}

	return text
}

// costText is the session's cost in dollars, or "by plan" for a model without a per-token price.
func costText(p rowtext.Paint, r report) string {
	if !r.priced() {
		return p.Do(rowtext.TokenMuted, "by plan")
	}

	return p.Do(rowtext.TokenAccent, fmt.Sprintf("$%.2f", r.cost()))
}

// extraLog holds the branch's usage entries, which never change once written. The zero value is ready.
type extraLog struct{ byID map[string]map[string]any }

// read is the model usage extensions recorded on the branch with appendUsage; nil when PiG can't say.
func (l *extraLog) read(ctx sdk.Context, branch []sdk.BranchEntry) []stats.Extra {
	var ids, unread []string

	for _, e := range branch {
		if e.Type != "usage" {
			continue
		}

		ids = append(ids, e.ID)
		if _, ok := l.byID[e.ID]; !ok {
			unread = append(unread, e.ID)
		}
	}

	raws, err := sessionlog.Raws(ctx, unread)
	if err != nil {
		return nil
	}

	for _, raw := range raws {
		l.keep(raw)
	}

	entries := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		if entry, ok := l.byID[id]; ok {
			entries = append(entries, entry)
		}
	}

	return stats.ExtraUsage(entries)
}

// keep stores a usage entry by its ID.
func (l *extraLog) keep(raw json.RawMessage) {
	var entry map[string]any
	if json.Unmarshal(raw, &entry) != nil {
		return
	}

	id, ok := entry["id"].(string)
	if !ok {
		return
	}

	if l.byID == nil {
		l.byID = map[string]map[string]any{}
	}

	l.byID[id] = entry
}

// branchTotals sums the assistant messages' tokens and counts the tool calls by tool.
func branchTotals(branch []sdk.BranchEntry) (stats.Totals, map[string]int) {
	var t stats.Totals

	calls := map[string]int{}

	for _, entry := range branch {
		for _, call := range entry.ToolCalls {
			calls[call.Name]++
		}

		if entry.Role != stats.RoleAssistant || entry.Usage == nil {
			continue
		}

		t.Input += entry.Usage.Input
		t.Output += entry.Usage.Output
		t.CacheRead += entry.Usage.CacheRead
		t.CacheWrite += entry.Usage.CacheWrite
		t.Messages++
	}

	return t, calls
}

// promptRows is the /prompts screen: the system prompt, wrapped.
func promptRows(p rowtext.Paint, text string, width int) []string {
	var rows []string

	for line := range strings.SplitSeq(text, "\n") {
		if line == "" {
			rows = append(rows, "")

			continue
		}

		for _, wrapped := range rowtext.Wrap(line, width) {
			rows = append(rows, p.Do(rowtext.TokenText, wrapped))
		}
	}

	return rows
}
