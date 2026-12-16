package crush

import (
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush/internal/stats"
)

// gather reads the report's data from PiG.
func gather(ctx sdk.Context, live *state) report {
	r := report{
		Model: ctx.Model(), Provider: ctx.ModelProvider(), Prompt: readPrompt(ctx),
		Calls: map[string]int{}, Now: time.Now(),
	}

	r.Thinking, _ = ctx.GetThinkingLevel()

	r.Window, r.Used, r.Known = contextUsage(ctx)

	r.Rates = modelRates(ctx)

	branch, err := ctx.GetBranch()
	if err == nil {
		r.Totals, r.Calls = branchTotals(branch)
	}

	live.mu.Lock()
	r.Quota = pickQuota(live.quotas, ctx.ModelProvider())
	live.mu.Unlock()

	return r
}

// modelRates reads the current model's prices per million tokens; all zero when PiG has none.
func modelRates(ctx sdk.Context) rates {
	info, err := ctx.GetModelInfo()
	if err != nil || info == nil {
		return rates{}
	}

	return rates{info.InputCostPer1M, info.OutputCostPer1M, info.CacheReadCostPer1M, info.CacheWriteCostPer1M}
}

// contextUsage is the model's window and PiG's token count in it; known is false while PiG lacks the count.
func contextUsage(ctx sdk.Context) (window, used int, known bool) {
	usage, err := ctx.GetContextUsage()
	if err != nil {
		return 0, 0, false
	}

	return usageOf(usage)
}

// usageOf reads PiG's context usage; known is false for no usage at all or while PiG lacks the token count.
func usageOf(usage *sdk.ContextUsage) (window, used int, known bool) {
	if usage == nil {
		return 0, 0, false
	}

	if usage.Tokens == nil {
		return usage.ContextWindow, 0, false
	}

	return usage.ContextWindow, *usage.Tokens, true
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
