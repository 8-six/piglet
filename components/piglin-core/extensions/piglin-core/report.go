package piglincore

import (
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/piglin-core/internal/stats"
)

// report is what the live state's context and cost objects are built from.
type report struct {
	Model string
	// Used is PiG's token count in context, Window the model's window; Known is false while PiG lacks the count.
	Used, Window int
	Known        bool

	Prompt prompt
	Totals stats.Totals
	Rates  rates
	Calls  map[string]int // tool calls on the branch, by tool name
	Extra  []stats.Extra  // model usage extensions recorded on the branch, such as subagents
}

// rates are the model's prices in dollars per million tokens; all zero for a model billed by plan.
type rates struct {
	Input, Output, CacheRead, CacheWrite float64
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
