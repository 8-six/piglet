package crushcacheawareprune

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-cache-aware-prune/internal/engine"
)

// publish emits the report on the event bus when it changed since the last one.
func publish(ctx sdk.Context, p *engine.State) {
	window, used := 0, (*int)(nil)

	usage, err := ctx.GetContextUsage()
	if err == nil && usage != nil {
		window, used = usage.ContextWindow, usage.Tokens
	}

	body, err := json.Marshal(reportOf(p.Figures(window, used), p.Pruned()))
	if err != nil || !p.Changed(body) {
		return
	}

	// Events are best effort; without the bus the panel stays empty.
	_ = ctx.Events().Emit(PruneChannel, json.RawMessage(body))
}

// reportOf is the published shape of the figures and the pruned calls.
func reportOf(f engine.Figures, pruned []engine.Pruned) Report {
	return Report{
		Pruned:  callsOf(pruned),
		Enabled: f.Enabled, Paused: f.Paused, Requests: f.Requests,
		Profile: Profile{
			Name: f.ProfileName, Read: f.Read, Write: f.Write, TTLSeconds: int(f.TTL.Seconds()),
			TTLObserved: f.TTLObserved, Known: f.Known,
		},
		Cache: Cache{State: f.CacheState, LastResponseAt: f.LastResponseAt},
		Applied: Applied{
			Results: f.Results, LastRequest: f.LastRequest, Tokens: f.Tokens, ByKind: f.ByKind,
			FreeBatches: f.FreeBatches, WarmBatches: f.WarmBatches,
		},
		Pending:  Pending{Results: f.PendingResults, Tokens: f.PendingTokens},
		Decision: Decision{Apply: f.Apply, Warm: f.Warm, Reason: f.Reason},
		Cap: Cap{
			Enabled: f.CapEnabled, Active: f.CapActive, MaxTokens: f.MaxTokens, Window: f.Window, Used: f.Used,
			Percent: f.Percent, Compacting: f.Compacting, Compactions: f.Compactions,
		},
		Compress: Compress{Enabled: f.CompressEnabled, Results: f.CompressResults},
	}
}

// statusKey is the footer status entry this extension owns.
const statusKey = "crush-cache-aware-prune"

// showStatus puts what pruning did in the footer, or clears it.
func showStatus(ctx sdk.Context, p *engine.State) {
	if !ctx.HasUI() {
		return
	}

	text := p.StatusText()
	if text == "" {
		ctx.ClearStatus(statusKey)

		return
	}

	ctx.SetStatus(statusKey, text)
}

// noResult is what an event handler returns when it changes nothing.
func noResult() (any, error) {
	return nil, nil //nolint:nilnil // PiG's handler signature
}

// debugf writes to stderr when PIG_CRUSH_PRUNE_DEBUG is set.
func debugf(format string, args ...any) {
	if os.Getenv("PIG_CRUSH_PRUNE_DEBUG") != "" {
		// Nowhere to report a failed log write.
		_, _ = fmt.Fprintf(os.Stderr, "crush-cache-aware-prune: "+format+"\n", args...)
	}
}

// callsOf is the published shape of the pruned calls.
func callsOf(pruned []engine.Pruned) []Call {
	calls := make([]Call, 0, len(pruned))
	for _, p := range pruned {
		calls = append(calls, Call{ID: p.ID, Tool: p.Tool, Target: p.Target, Kind: p.Kind, Turn: p.Turn, Tokens: p.Tokens})
	}

	return calls
}
