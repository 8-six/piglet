package pigprune

import (
	"encoding/json"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-prune/internal/engine"
)

// publish emits the report on the event bus when it changed since the last one.
func publish(ctx sdk.Context, p *engine.State) {
	window, used := 0, (*int)(nil)

	usage, err := ctx.GetContextUsage()
	if err == nil && usage != nil {
		window, used = usage.ContextWindow, usage.Tokens
	}

	model := modelOf(ctx)
	host, _ := hostCompaction(ctx, model)

	body, err := json.Marshal(reportOf(p.Figures(model, window, used, host), p.Pruned()))
	if err != nil || !p.Changed(body) {
		return
	}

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
			RebuildCost: f.RebuildCost, NetSavings: f.NetSavings,
		},
		Pending: Pending{Results: f.PendingResults, Tokens: f.PendingTokens},
		Decision: Decision{
			Apply: f.Apply, Warm: f.Warm, Reason: f.Reason,
			Horizon: f.DecisionHorizon, Removed: f.DecisionRemoved, Tail: f.DecisionTail,
			Margin: f.DecisionMargin, Saving: f.DecisionSaving, Rebuild: f.DecisionRebuild,
			RebuildCost: f.DecisionPaid,
		},
		Cap: Cap{
			Enabled: f.CapEnabled, Active: f.CapActive, MaxTokens: f.MaxTokens, Window: f.Window, Used: f.Used,
			Percent: f.Percent, Compacting: f.Compacting, Compactions: f.Compactions,
			PreExpiries: f.PreExpiries,
		},
		Compress: Compress{
			Enabled: f.CompressEnabled, Results: f.CompressResults,
			Queued: f.QueuedCompress, QueuedTokens: f.QueuedTokens,
		},
		Nudge:    NudgeReport{Count: f.NudgeCount, LastTokens: f.LastNudgeTokens, LastAt: f.LastNudgeAt},
		Settings: SettingsStatus{Errors: f.SettingsErrors, UnknownKeys: f.SettingsUnknownKeys},
	}
}

// statusKey is the footer status entry this extension owns.
const statusKey = "pig-prune"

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
