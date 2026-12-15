package bridge

import (
	"fmt"
	"slices"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/trace"
)

// Every function here that takes a *QueryContext locks q.mu itself, once, and calls only *Locked helpers underneath.
// Pushing to a ModelEventStream never blocks, so events are pushed under the lock.

// recordUsage applies one usage frame and logs the same debug line at every call site.
func (b *Bridge) recordUsage(output map[string]any, usage SdkUsage, model map[string]any) {
	report := updateUsage(output, usage, model)
	u := obj(output["usage"])

	reasoning := ""
	if report.Reasoning != nil {
		reasoning = fmt.Sprintf(" reasoning=%d", *report.Reasoning)
	}

	b.debugf(
		"usage: in=%v out=%v cacheRead=%v cacheWrite=%v total=%v%s cachePct=%d%% model=%v",
		u[keyInput], u[keyOutput], u[keyCacheRead], u[keyCacheWrite], u["totalTokens"], reasoning, report.CachePct,
		model["id"],
	)

	if trace.Enabled() {
		trace.Event("usage", map[string]any{
			keyModel: model["id"], keyInput: u[keyInput], keyOutput: u[keyOutput],
			keyCacheRead: u[keyCacheRead], keyCacheWrite: u[keyCacheWrite], "cacheWrite1h": u["cacheWrite1h"],
		})
	}
}

// logServedContextWindow logs the context window an SDK result message says was served, which can differ from the one
// pi registered (issue #18).
func (b *Bridge) logServedContextWindow(label string, frame, model map[string]any) {
	usage := obj(frame["modelUsage"])

	keys := make([]string, 0, len(usage))
	for k := range usage {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	show := func(v any) any {
		if v == nil {
			return "?"
		}

		return v
	}
	for _, k := range keys {
		v := obj(usage[k])
		b.debugf("%s: served contextWindow=%v maxOutputTokens=%v servedModel=%s registered=%v",
			label, show(v["contextWindow"]), show(v["maxOutputTokens"]), k, model["contextWindow"])
	}
}
