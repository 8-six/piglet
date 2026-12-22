package piglincore

import (
	"slices"
	"time"

	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/piglin-core/internal/stats"
)

const (
	perMillion = 1e6 // prices are per million tokens
	percentOf  = 100
)

// report is everything the /context, /tools and /cost screens show.
type report struct {
	Model, Provider, Thinking string
	// Used is PiG's token count in context, Window the model's window; Known is false while PiG lacks the count.
	Used, Window int
	Known        bool

	Prompt prompt
	Quota  *quotaEntry
	Totals stats.Totals
	Rates  rates
	Calls  map[string]int // tool calls on the branch, by tool name
	Extra  []stats.Extra  // model usage extensions recorded on the branch, such as subagents
	Now    time.Time
}

// rates are the model's prices in dollars per million tokens; all zero for a model billed by plan.
type rates struct {
	Input, Output, CacheRead, CacheWrite float64
}

// priced reports whether the session has a per-token price: the model has one, or an extension recorded a cost.
func (r report) priced() bool { return r.Rates != rates{} || r.extraCost() > 0 }

// cost is the spend in dollars, extensions' recorded usage included.
func (r report) cost() float64 {
	t, k := r.Totals, r.Rates

	return (float64(t.Input)*k.Input+float64(t.Output)*k.Output+
		float64(t.CacheRead)*k.CacheRead+float64(t.CacheWrite)*k.CacheWrite)/perMillion + r.extraCost()
}

// extraCost is the dollars of the model usage extensions recorded.
func (r report) extraCost() float64 {
	var sum float64

	for _, e := range r.Extra {
		sum += e.Cost
	}

	return sum
}

// part is one category of the context window.
type part struct {
	Label  string
	Tokens int
	Token  string // theme token of its dot
}

// breakdown splits the window into categories.
func (r report) breakdown() []part {
	var system, mcp int

	for _, t := range r.Prompt.tools {
		switch {
		case !t.Active:
		case t.MCP:
			mcp += t.Tokens
		default:
			system += t.Tokens
		}
	}

	prompt := max(estimate(r.Prompt.text)-r.Prompt.skillTokens-r.Prompt.memory, 0)
	fixed := prompt + system + mcp + r.Prompt.skillTokens + r.Prompt.memory

	used := fixed
	if r.Known {
		used = r.Used
	}

	parts := []part{
		{"Messages", max(used-fixed, 0), rowtext.TokenAccent},
		{"System tools", system, rowtext.TokenText},
		{"System prompt", prompt, rowtext.TokenSuccess},
		{"Skills", r.Prompt.skillTokens, rowtext.TokenAccent},
		{"MCP server tools", mcp, rowtext.TokenMuted},
		{"Memory files", r.Prompt.memory, rowtext.TokenMuted},
	}

	if r.Window > 0 {
		parts = append(parts, part{"Free space", max(r.Window-max(used, fixed), 0), rowtext.TokenDim})
	}

	return slices.DeleteFunc(parts, func(s part) bool { return s.Tokens == 0 })
}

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
		r.Extra = (&extraLog{}).read(ctx, branch)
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
