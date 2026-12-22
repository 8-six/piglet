package bridge

import (
	"encoding/json"
	"maps"
	"math"
	"slices"
	"strings"
	"time"
)

// percentScale turns a 0..1 share into a percentage.
const percentScale = 100

// SdkUsage is the usage counters Claude Code reports (usage.ts SdkUsage).
type SdkUsage struct {
	InputTokens              *int
	OutputTokens             *int
	CacheReadInputTokens     *int
	CacheCreationInputTokens *int
	// CacheWrite1h is cache_creation.ephemeral_1h_input_tokens: the part of the cache write made with the 1-hour TTL.
	CacheWrite1h *int
	// ThinkingTokens is output_tokens_details.thinking_tokens; no flat spelling exists.
	ThinkingTokens *int
}

// UsageReport is what updateUsage derived but does not store on the message.
type UsageReport struct {
	// CachePct is the cache-read share of the prompt as a whole percentage; 0 when the prompt is empty.
	CachePct int
	// Reasoning is the thinking tokens carried by THIS frame, nil when it carried none.
	Reasoning *int
}

// parseSdkUsage reads a decoded usage object; anything that is not a number is absent.
func parseSdkUsage(raw map[string]any) SdkUsage {
	details := obj(raw["output_tokens_details"])
	creation := obj(raw["cache_creation"])

	return SdkUsage{
		InputTokens: optInt(raw["input_tokens"]), OutputTokens: optInt(raw["output_tokens"]),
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

// calculateCost is pi-ai's calculateCost: per-million-token rates from the model's cost fields.
func calculateCost(model, usage map[string]any, input, out, cacheRead, cacheWrite int) {
	rates := obj(model["cost"])
	per := func(rate any, tokens int) float64 {
		r, _ := number(rate)

		return r / 1_000_000 * float64(tokens)
	}
	inputCost, outputCost := per(rates[keyInput], input), per(rates[keyOutput], out)
	cacheReadCost, cacheWriteCost := per(rates[keyCacheRead], cacheRead), per(rates[keyCacheWrite], cacheWrite)
	cost := map[string]any{
		keyInput: inputCost, keyOutput: outputCost, keyCacheRead: cacheReadCost, keyCacheWrite: cacheWriteCost,
		"total": inputCost + outputCost + cacheReadCost + cacheWriteCost,
	}
	usage["cost"] = cost
}

// Window groups of a [UsageLimit]: the five-hour window and the weekly ones.
const (
	// GroupSession is the five-hour window.
	GroupSession = "session"
	// GroupWeekly is a seven-day window, of all models or of one.
	GroupWeekly = "weekly"
)

// UsageLimit is one plan limit: Utilization is a percentage (0-100), ResetsAt a Unix time in seconds or 0 when unknown.
type UsageLimit struct {
	ID          string
	Label       string
	Group       string
	Model       string
	Utilization float64
	ResetsAt    int64
}

// UsageSnapshot is the plan's usage as one read of it gave it.
type UsageSnapshot struct {
	// Plan is the plan name ("Max", "Pro"), "" when unknown.
	Plan      string
	UpdatedAt int64
	Limits    []UsageLimit
}

// UsagePublisher is the optional Host surface that takes a usage snapshot. The host owns the wire format.
type UsagePublisher interface {
	PublishUsage(snapshot UsageSnapshot) error
}

// UsageFromReply builds a snapshot from a get_usage reply; ok is false when it has no windows.
func UsageFromReply(raw json.RawMessage, plan string, now time.Time) (UsageSnapshot, bool) {
	var r usageReply
	if json.Unmarshal(raw, &r) != nil || r.RateLimits == nil {
		return UsageSnapshot{}, false
	}

	s := UsageSnapshot{Plan: planLabel(plan), UpdatedAt: now.Unix()}
	add := func(limit UsageLimit, w *usageWindow) {
		if w == nil {
			return
		}

		limit.Utilization = w.Utilization
		if !w.ResetsAt.IsZero() {
			limit.ResetsAt = w.ResetsAt.Unix()
		}

		s.Limits = append(s.Limits, limit)
	}

	add(UsageLimit{ID: windowFiveHour, Label: "5h", Group: GroupSession}, r.RateLimits.FiveHour)
	add(UsageLimit{ID: windowSevenDay, Label: labelWeekly, Group: GroupWeekly}, r.RateLimits.SevenDay)

	for i := range r.RateLimits.ModelScoped {
		w := &r.RateLimits.ModelScoped[i]
		add(UsageLimit{ID: "model:" + w.DisplayName, Label: labelWeekly, Group: GroupWeekly, Model: w.DisplayName}, w)
	}

	return s, len(s.Limits) > 0
}

// UsageFromWindows builds a snapshot from a rate_limit_event's unified windows (utilization 0..1).
func UsageFromWindows(windows map[string]*UsageWindow, plan string, now time.Time) (UsageSnapshot, bool) {
	s := UsageSnapshot{Plan: planLabel(plan), UpdatedAt: now.Unix()}

	for _, name := range slices.Sorted(maps.Keys(windows)) {
		w := windows[name]
		if w == nil || w.Utilization == nil {
			continue
		}

		limit := UsageLimit{ID: name, Label: name, Group: GroupWeekly, Utilization: *w.Utilization * percentScale}
		switch name {
		case windowFiveHour:
			limit.Label, limit.Group = "5h", GroupSession
		case windowSevenDay:
			limit.Label = labelWeekly
		default:
			// Any other window keeps its own name as label and the weekly group.
		}

		if w.ResetsAt != nil {
			limit.ResetsAt = int64(*w.ResetsAt)
		}

		s.Limits = append(s.Limits, limit)
	}

	return s, len(s.Limits) > 0
}

func planLabel(plan string) string {
	if plan == "" {
		return ""
	}

	return strings.ToUpper(plan[:1]) + plan[1:]
}

// publishUsage hands a snapshot to a host that takes usage.
func (b *Bridge) publishUsage(host Host, s UsageSnapshot) {
	pub, ok := host.(UsagePublisher)
	if !ok {
		return
	}

	err := pub.PublishUsage(s)
	if err != nil {
		b.debugf("publish usage: %v", err)
	}
}
