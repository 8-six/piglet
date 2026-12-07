package bridge

import "math"

// percentScale turns a 0..1 share into a percentage.
const percentScale = 100

// SdkUsage is the usage counters Claude Code reports (usage.ts SdkUsage). Every field is a pointer because
// message_start, message_delta and a complete assistant message each carry a different subset; nil means absent.
type SdkUsage struct {
	InputTokens              *int
	OutputTokens             *int
	CacheReadInputTokens     *int
	CacheCreationInputTokens *int
	// CacheWrite1h is cache_creation.ephemeral_1h_input_tokens: the part of the cache write made with the 1-hour TTL.
	// Extensions read it (usage.cacheWrite1h) to learn which TTL is in use.
	CacheWrite1h *int
	// ThinkingTokens is output_tokens_details.thinking_tokens; no flat spelling exists.
	ThinkingTokens *int
}

// UsageReport is what updateUsage derived but does not store on the message.
type UsageReport struct {
	// CachePct is the cache-read share of the prompt as a whole percentage; 0 when the prompt is empty.
	CachePct int
	// Reasoning is the thinking tokens carried by THIS frame, nil when it carried none. Distinct from
	// output.usage.reasoning, which keeps the last value seen.
	Reasoning *int
}

// parseSdkUsage reads a decoded usage object; anything that is not a number is absent.
func parseSdkUsage(raw map[string]any) SdkUsage {
	details := obj(raw["output_tokens_details"])
	creation := obj(raw["cache_creation"])

	return SdkUsage{
		InputTokens:              optInt(raw["input_tokens"]),
		OutputTokens:             optInt(raw["output_tokens"]),
		CacheReadInputTokens:     optInt(raw["cache_read_input_tokens"]),
		CacheCreationInputTokens: optInt(raw["cache_creation_input_tokens"]),
		CacheWrite1h:             optInt(creation["ephemeral_1h_input_tokens"]),
		ThinkingTokens:           optInt(details["thinking_tokens"]),
	}
}

func optInt(v any) *int {
	if f, ok := number(v); ok {
		n := int(f)

		return &n
	}

	return nil
}

// number reads any numeric representation a decoded frame or a Go-built map may hold.
func number(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case float64:
		return n, true
	}

	return 0, false
}

func intOf(v any) int {
	f, _ := number(v)

	return int(f)
}

// updateUsage applies one SDK usage frame onto output["usage"], then recomputes the token total and cost. Counters the
// frame omits keep their previous value.
func updateUsage(output map[string]any, u SdkUsage, model map[string]any) UsageReport {
	usage := obj(output["usage"])
	if usage == nil {
		usage = map[string]any{}
		output["usage"] = usage
	}

	if u.InputTokens != nil {
		usage[keyInput] = *u.InputTokens
	}

	if u.OutputTokens != nil {
		usage[keyOutput] = *u.OutputTokens
	}

	if u.CacheReadInputTokens != nil {
		usage[keyCacheRead] = *u.CacheReadInputTokens
	}

	if u.CacheCreationInputTokens != nil {
		usage[keyCacheWrite] = *u.CacheCreationInputTokens
	}

	if u.CacheWrite1h != nil {
		usage["cacheWrite1h"] = *u.CacheWrite1h
	}
	// A subset of output tokens, never a separate addend in the total or in cost.
	if u.ThinkingTokens != nil {
		usage["reasoning"] = *u.ThinkingTokens
	}

	input, out := intOf(usage[keyInput]), intOf(usage[keyOutput])
	cacheRead, cacheWrite := intOf(usage[keyCacheRead]), intOf(usage[keyCacheWrite])
	usage["totalTokens"] = input + out + cacheRead + cacheWrite
	calculateCost(model, usage, input, out, cacheRead, cacheWrite)

	report := UsageReport{Reasoning: u.ThinkingTokens}
	if prompt := input + cacheRead + cacheWrite; prompt > 0 {
		report.CachePct = int(math.Round(float64(cacheRead) / float64(prompt) * percentScale))
	}

	return report
}

// calculateCost is pi-ai's calculateCost: per-million-token rates from the model's cost fields. The bridge zeroes those
// rates, so real cost is zero. pi-ai's cost.tiers and usage.cacheWrite1h are left out of the cost: with zero rates they
// give the same zeros. usage.cacheWrite1h is still reported, as a token count.
func calculateCost(model, usage map[string]any, input, out, cacheRead, cacheWrite int) {
	rates := obj(model["cost"])
	per := func(rate any, tokens int) float64 {
		r, _ := number(rate)

		return r / 1_000_000 * float64(tokens)
	}
	inputCost, outputCost := per(rates[keyInput], input), per(rates[keyOutput], out)
	cacheReadCost, cacheWriteCost := per(rates[keyCacheRead], cacheRead), per(rates[keyCacheWrite], cacheWrite)
	cost := map[string]any{
		keyInput:      inputCost,
		keyOutput:     outputCost,
		keyCacheRead:  cacheReadCost,
		keyCacheWrite: cacheWriteCost,
		"total":       inputCost + outputCost + cacheReadCost + cacheWriteCost,
	}
	usage["cost"] = cost
}
