package piglincore

import (
	"encoding/json"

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
