package crushcacheawareprune

import (
	"fmt"
	"sync"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-cache-aware-prune/internal/engine"
)

// sessionStart rereads the settings for the session's directory, rebuilds the state from the session's entries,
// announces the settings page and publishes the report.
func sessionStart(p *engine.State) sdk.EventFunc {
	var once sync.Once

	announce := announcer(p)

	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		dir, _ := sdk.AgentDir() // without an agent directory the settings keep their defaults
		p.UseSettings(dir, ctx.Cwd())

		entries, err := ctx.GetEntries()
		if err != nil {
			entries = nil
		}

		p.Restore(entries)

		failure := p.SettingsFailure()
		if failure != nil && ctx.HasUI() {
			ctx.Notify(fmt.Sprintf("crush-cache-aware-prune: %v", failure), "warning")
		}

		announce(ctx)

		once.Do(func() {
			// Events are best effort; without the bus the panel stays empty.
			_, _ = ctx.Events().On(PruneRequest, func(ctx sdk.Context, _ any) error {
				p.Forget()
				publish(ctx, p)

				return nil
			})
		})

		publish(ctx, p)

		return noResult()
	}
}

// contextEvent rewrites the messages of each request: applied prunes always, new ones when the gate allows.
func contextEvent(p *engine.State) sdk.EventFunc {
	return func(ctx sdk.Context, data map[string]any) (any, error) {
		messages, _ := data["messages"].([]any)

		req := engine.Request{
			Messages: messages, Model: modelOf(ctx), CurrentProvider: ctx.ModelProvider(), CurrentModel: ctx.Model(),
		}

		res := p.Rewrite(req)
		if res.Save != nil {
			err := ctx.AppendEntry(engine.EntryType, *res.Save)
			if err != nil {
				debugf("save prunes: %v", err)
			}
		}

		showStatus(ctx, p)
		publish(ctx, p)

		if res.Messages == nil {
			return noResult()
		}

		return map[string]any{"messages": res.Messages}, nil
	}
}

// modelOf is the active model with its cache prices from PiG's registry.
func modelOf(ctx sdk.Context) engine.Model {
	m := engine.Model{Provider: ctx.ModelProvider(), ID: ctx.Model()}

	info, err := ctx.GetModelInfo()
	if err == nil && info != nil {
		m.Input, m.CacheRead, m.CacheWrite = info.InputCostPer1M, info.CacheReadCostPer1M, info.CacheWriteCostPer1M
		if m.Provider == "" {
			m.Provider = info.Provider
		}
	}

	return m
}

// messageEnd learns the cache TTL in use from each response's usage.
func messageEnd(p *engine.State) sdk.EventFunc {
	return func(_ sdk.Context, data map[string]any) (any, error) {
		p.MessageEnd(data)

		return noResult()
	}
}

// sessionCompact marks the cached prefix as lost by a compaction, so pending prunes ride along on the next request.
func sessionCompact(p *engine.State) sdk.EventFunc {
	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		p.Invalidate()
		publish(ctx, p)

		return noResult()
	}
}

// modelSelect marks the cached prefix as lost by a model change, so pending prunes ride along on the next request.
func modelSelect(p *engine.State) sdk.EventFunc {
	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		p.Invalidate()
		publish(ctx, p)

		return noResult()
	}
}

// agentEnd saves the statistics and applies the context cap: when the run left the context above the cap, it compacts,
// as PiG's own auto-compaction would.
func agentEnd(p *engine.State) sdk.EventFunc {
	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		defer publish(ctx, p)

		st, ok := p.StatsToSave()
		if ok {
			err := ctx.AppendEntry(engine.StatsType, st)
			if err != nil {
				debugf("save stats: %v", err)
			}
		}

		usage, err := ctx.GetContextUsage()
		if err != nil || usage == nil {
			return noResult()
		}

		allowed := func() bool {
			all, err := ctx.GetSettings()

			return err != nil || engine.CompactionAllowed(all, ctx.ModelProvider(), ctx.Model())
		}

		start, ok := p.BeginCap(usage.Tokens, usage.ContextWindow, allowed)
		if !ok {
			return noResult()
		}

		done := func() {
			p.EndCap()
			publish(ctx, p)
		}

		if ctx.HasUI() {
			ctx.Notify(fmt.Sprintf("Context %s is past the %s cap: compacting.",
				engine.Short(start.Tokens), engine.Short(start.Limit)), "info")
		}

		ctx.CompactWithOptions(sdk.CompactOptions{
			OnComplete: func(map[string]any) { done() },
			OnError: func(err error) {
				debugf("context cap compaction: %v", err)
				done()
			},
		})

		return noResult()
	}
}
