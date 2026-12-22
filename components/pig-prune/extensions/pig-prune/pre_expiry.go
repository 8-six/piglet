package pigprune

import (
	"fmt"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-prune/internal/engine"
)

// schedulePreExpiry arms the pre-expiry timer from the session's current context usage when idle.
func schedulePreExpiry(ctx sdk.Context, p *engine.State, timer *preExpiryTimer) {
	if !isIdleAndNoPending(ctx) {
		return
	}

	usage, err := ctx.GetContextUsage()
	if err != nil || usage == nil || usage.Tokens == nil {
		return
	}

	model := modelOf(ctx)

	pre, ok := p.SchedulePreExpiry(model, timer.now(), *usage.Tokens, hostWarming(ctx))
	if !ok {
		return
	}

	tokens := *usage.Tokens

	timer.set(pre.Delay, func() { runPreExpiry(ctx, p, timer, pre.Gen, tokens) })
}

// saveQueueFlush applies queued compressions at a settled free cache moment and saves both the applied batch and the
// cleared queue.
func saveQueueFlush(ctx sdk.Context, p *engine.State, model engine.Model, now time.Time) {
	entry, cleared := p.FlushQueue(model, now)
	if cleared == nil {
		return
	}

	if entry != nil {
		err := ctx.AppendEntry(engine.EntryType, *entry)
		if err != nil {
			debugf("save flushed queue prunes: %v", err)
		}
	}

	err := ctx.AppendEntry(engine.QueueType, *cleared)
	if err != nil {
		debugf("save cleared queue: %v", err)
	}
}

// startCapCompaction starts a context cap compaction and ends the cap flag when done.
func startCapCompaction(ctx sdk.Context, p *engine.State, start engine.CapStart) {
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
}

// runPreExpiry rechecks that the session is idle with no pending messages and that PiG still permits compaction,
// then starts the scheduled pre-expiry compaction.
func runPreExpiry(ctx sdk.Context, p *engine.State, timer *preExpiryTimer, gen, tokens int) {
	if !isIdleAndNoPending(ctx) {
		p.CancelPreExpiry()

		return
	}

	model := modelOf(ctx)
	allowed := func() bool {
		_, ok := hostCompaction(ctx, model)

		return ok
	}

	start, ok := p.BeginPreExpiry(gen, timer.now(), tokens, allowed)
	if !ok {
		return
	}

	done := func() {
		p.EndCap()
		publish(ctx, p)
	}

	if ctx.HasUI() {
		ctx.Notify(fmt.Sprintf("Compacting %s tokens before the prompt cache expires.", engine.Short(start.Tokens)), "info")
	}

	ctx.CompactWithOptions(sdk.CompactOptions{
		OnComplete: func(map[string]any) { done() },
		OnError: func(err error) {
			debugf("pre-expiry compaction: %v", err)
			done()
		},
	})
}

// activity cancels any pending pre-expiry compaction on session activity.
func activity(p *engine.State, timer *preExpiryTimer) sdk.EventFunc {
	return func(_ sdk.Context, _ map[string]any) (any, error) {
		timer.cancel()
		p.CancelPreExpiry()

		return noResult()
	}
}
