package pigprune

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/8-six/piglin/extensions/pig-kit/sessionlog"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-prune/internal/engine"
)

// sessionStart reloads settings, restores state from the branch and publishes the report.
func sessionStart(p *engine.State, timer *preExpiryTimer) sdk.EventFunc {
	var once sync.Once

	announce := announcer(p)

	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		timer.start()
		p.CancelPreExpiry()

		dir, _ := sdk.AgentDir() // without an agent directory the settings keep their defaults
		p.UseSettings(dir, ctx.Cwd())

		p.Restore(branchRaws(ctx))
		checkProtectedTools(ctx, p)

		failure := p.SettingsFailure()
		if failure != nil && ctx.HasUI() {
			ctx.Notify(fmt.Sprintf("pig-prune: %v", failure), "warning")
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

		schedulePreExpiry(ctx, p, timer)
		publish(ctx, p)

		return noResult()
	}
}

// usageCursor is the last branch entry whose usage was read, so each request reads only the newer ones.
type usageCursor struct {
	mu   sync.Mutex
	last string
}

// observe reads usage from the new branch entries, counting cache_warm writes as refreshes.
func (c *usageCursor) observe(ctx sdk.Context, p *engine.State) {
	c.mu.Lock()
	defer c.mu.Unlock()

	branch, err := ctx.GetBranch()
	if err != nil {
		debugf("read session branch: %v", err)

		return
	}

	ids, _ := sessionlog.IDsAfter(branch, c.last)

	raws, err := sessionlog.Raws(ctx, ids)
	if err != nil {
		debugf("read session entries: %v", err)

		return
	}

	if len(raws) > 0 {
		p.ObserveUsage(raws)

		c.last = ids[len(ids)-1]
	}
}

// branchRaws reads the active branch, so state follows forks and tree navigation.
func branchRaws(ctx sdk.Context) []json.RawMessage {
	branch, err := ctx.GetBranch()
	if err != nil {
		debugf("read session branch: %v", err)

		return nil
	}

	ids, _ := sessionlog.IDsAfter(branch, "")

	raws, err := sessionlog.Raws(ctx, ids)
	if err != nil {
		debugf("read session entries: %v", err)
	}

	return raws
}

// checkProtectedTools warns about a protected tool that is not registered, as after a rename.
func checkProtectedTools(ctx sdk.Context, p *engine.State) {
	tools, err := ctx.GetAllTools()
	if err != nil {
		debugf("list session tools: %v", err)

		return
	}

	registered := make(map[string]bool, len(tools))
	for _, tool := range tools {
		registered[tool.Name] = true
	}

	missing := engine.MissingProtectedTools(p.ProtectedToolNames(), registered)
	if len(missing) > 0 && ctx.HasUI() {
		ctx.Notify("pig-prune: protected tools are not registered: "+strings.Join(missing, ", "), "warning")
	}
}

// hostCompaction reads PiG's compaction settings; false means do nothing.
func hostCompaction(ctx sdk.Context, model engine.Model) (engine.CompactionSettings, bool) {
	all, err := ctx.GetSettings()

	return engine.PiGCompaction(all, err, model.Provider, model.ID)
}

func hostWarming(ctx sdk.Context) engine.CacheWarming {
	all, err := ctx.GetSettings()

	return engine.PiGCacheWarming(all, err)
}

// isIdleAndNoPending treats a host failure as busy.
func isIdleAndNoPending(ctx sdk.Context) bool {
	idle, err := ctx.IsIdle()
	if err != nil || !idle {
		return false
	}

	pending, err := ctx.HasPendingMessages()
	if err != nil || pending {
		return false
	}

	return true
}

// contextEvent applies prunes to each request and saves queued compressions and nudges.
func contextEvent(p *engine.State, timer *preExpiryTimer, usage *usageCursor) sdk.EventFunc {
	return func(ctx sdk.Context, data map[string]any) (any, error) {
		timer.cancel()
		usage.observe(ctx, p)

		messages, _ := data["messages"].([]any)
		model := modelOf(ctx)
		window := 0

		current, err := ctx.GetContextUsage()
		if err == nil && current != nil {
			window = current.ContextWindow
		}

		host, _ := hostCompaction(ctx, model)
		req := engine.Request{
			Messages: messages, Model: model, CurrentProvider: model.Provider, CurrentModel: model.ID,
			Window: window, Host: host,
		}

		res := p.Rewrite(req)
		if res.Nudge != nil {
			deliverNudge(ctx, *res.Nudge)
		}

		saveResult(ctx, res)

		showStatus(ctx, p)
		publish(ctx, p)

		if res.Messages != nil {
			messages = res.Messages
		}

		if annotated, ok := recallNote(ctx, messages); ok {
			return map[string]any{"messages": annotated}, nil
		}

		if res.Messages == nil {
			return noResult()
		}

		return map[string]any{"messages": res.Messages}, nil
	}
}

// nudgeSendOptions delivers a nudge at the end of the next prompt without starting a turn.
func nudgeSendOptions() sdk.SendMessageOptions {
	return sdk.SendMessageOptions{DeliverAs: "nextTurn", TriggerTurn: sdk.Bool(false)}
}

// deliverNudge queues the compression nudge for the next turn; it never starts a turn itself.
func deliverNudge(ctx sdk.Context, nudge engine.Nudge) {
	err := ctx.SendMessage(engine.NudgeCustomType, nudge.Text, false, nudgeSendOptions())
	if err != nil {
		debugf("send nudge: %v", err)
	}
}

// saveResult persists the entries a rewrite produced.
func saveResult(ctx sdk.Context, res engine.Result) {
	if res.Save != nil {
		err := ctx.AppendEntry(engine.EntryType, *res.Save)
		if err != nil {
			debugf("save prunes: %v", err)
		}
	}

	if res.Queue != nil {
		err := ctx.AppendEntry(engine.QueueType, *res.Queue)
		if err != nil {
			debugf("save compress queue: %v", err)
		}
	}

	if res.Nudge != nil {
		err := ctx.AppendEntry(engine.NudgeType, *res.Nudge)
		if err != nil {
			debugf("save nudge: %v", err)
		}
	}
}

// modelOf is the active model with its cache prices from PiG's registry and its current provider/model identity.
func modelOf(ctx sdk.Context) engine.Model {
	m := engine.Model{Provider: ctx.ModelProvider(), ID: ctx.Model()}

	info, err := ctx.GetModelInfo()
	if err == nil && info != nil {
		m.Input, m.CacheRead, m.CacheWrite = info.InputCostPer1M, info.CacheReadCostPer1M, info.CacheWriteCostPer1M
		if m.Provider == "" {
			m.Provider = info.Provider
		}

		if m.ID == "" {
			m.ID = info.ID
		}
	}

	return m
}

// messageEnd learns the cache TTL in use from each response's usage and cancels pending pre-expiry compaction.
func messageEnd(p *engine.State, timer *preExpiryTimer) sdk.EventFunc {
	return func(_ sdk.Context, data map[string]any) (any, error) {
		timer.cancel()
		p.CancelPreExpiry()
		p.MessageEnd(data)

		return noResult()
	}
}

// sessionTree restores the new branch's state and reschedules pre-expiry compaction.
func sessionTree(p *engine.State, timer *preExpiryTimer) sdk.EventFunc {
	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		timer.cancel()
		p.CancelPreExpiry()
		p.Restore(branchRaws(ctx))
		schedulePreExpiry(ctx, p, timer)
		publish(ctx, p)

		return noResult()
	}
}

// sessionCompact marks the cached prefix lost, so pending prunes apply on the next request.
func sessionCompact(p *engine.State, timer *preExpiryTimer) sdk.EventFunc {
	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		timer.cancel()
		p.CancelPreExpiry()
		p.Invalidate()
		p.ResetUsageBaseline()
		publish(ctx, p)

		return noResult()
	}
}

// modelSelect switches the TTL profile to the new model and marks the cached prefix lost.
func modelSelect(p *engine.State, timer *preExpiryTimer) sdk.EventFunc {
	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		timer.cancel()
		p.CancelPreExpiry()
		p.SelectModel(modelOf(ctx))
		p.Invalidate()
		p.ResetUsageBaseline()
		publish(ctx, p)

		return noResult()
	}
}

// sessionShutdown stops the pre-expiry timer; repeated shutdowns are safe.
func sessionShutdown(p *engine.State, timer *preExpiryTimer) sdk.EventFunc {
	return func(_ sdk.Context, _ map[string]any) (any, error) {
		timer.stop()
		p.CancelPreExpiry()

		return noResult()
	}
}

// agentSettled saves statistics, flushes the queue, applies the cap and schedules pre-expiry compaction. agent_settled
// fires after retries and continuations, unlike agent_end.
func agentSettled(p *engine.State, timer *preExpiryTimer, seen *usageCursor) sdk.EventFunc {
	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		defer publish(ctx, p)

		timer.cancel()
		p.CancelPreExpiry()
		seen.observe(ctx, p)

		st, ok := p.StatsToSave()
		if ok {
			err := ctx.AppendEntry(engine.StatsType, st)
			if err != nil {
				debugf("save stats: %v", err)
			}
		}

		model := modelOf(ctx)
		saveQueueFlush(ctx, p, model, timer.now())

		usage, err := ctx.GetContextUsage()
		if err != nil || usage == nil {
			return noResult()
		}

		hostAllowed := func() (engine.CompactionSettings, bool) { return hostCompaction(ctx, model) }
		if start, ok := p.BeginCap(usage.Tokens, usage.ContextWindow, hostAllowed); ok {
			startCapCompaction(ctx, p, start)

			return noResult()
		}

		if usage.Tokens == nil || !isIdleAndNoPending(ctx) {
			return noResult()
		}

		pre, ok := p.SchedulePreExpiry(model, timer.now(), *usage.Tokens, hostWarming(ctx))
		if !ok {
			return noResult()
		}

		tokens := *usage.Tokens

		timer.set(pre.Delay, func() { runPreExpiry(ctx, p, timer, pre.Gen, tokens) })
		showStatus(ctx, p)

		return noResult()
	}
}
