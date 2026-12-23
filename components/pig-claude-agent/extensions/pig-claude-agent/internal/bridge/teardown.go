package bridge

import (
	"context"
	"fmt"
	"runtime/debug"

	"github.com/8-six/piglin/extensions/pig-kit/value"

	"github.com/8-six/piglin/extensions/pig-claude-agent/internal/ccproto"
)

// pumpPrompt writes the prompt stream to stdin and closes it at the end.
func (b *Bridge) pumpPrompt(ctx context.Context, client ccproto.Client, ps *PromptStream) {
	for {
		msg, ok := ps.Next(ctx)
		if !ok {
			break
		}

		err := client.WriteUser(msg)
		if err != nil {
			b.debugf("provider: write to Claude Code stdin failed: %v", err)
			ps.Fail(fmt.Errorf("write user message: %w", err))
		}
	}

	err := client.EndInput()
	if err != nil {
		b.debugf("provider: closing Claude Code stdin: %v", err)
	}
}

// runConsume runs a query to its end, then releases every waiting handler.
func (b *Bridge) runConsume(
	ctx context.Context, host Host, q *QueryContext, client ccproto.Client, complete func(consumeResult),
) {
	q.mu.Lock()
	ps := q.promptStream
	q.mu.Unlock()

	pumpDone := make(chan struct{})
	go func() {
		defer close(pumpDone)
		defer b.recoverHandler("pumpPrompt")

		if ps != nil {
			b.pumpPrompt(ctx, client, ps)
		}
	}()

	func() {
		defer func() {
			if r := recover(); r != nil {
				b.debugf("provider: recovered from panic: %v\n%s", r, debug.Stack())
				b.failQuery(q, fmt.Errorf("%w: %v", errInternal, r))
			}
		}()

		res := b.consumeQuery(ctx, host, q, client)
		b.debugf(
			"provider: consumeQuery completed, stopReason=%v, aborted=%t", b.turnField(q, "stopReason"), ctx.Err() != nil,
		)

		switch {
		case res.Abandoned:
			b.debugf("provider: discarded query completed, leaving session and stream to its replacement")
		case ctx.Err() != nil:
			b.finishAborted(q)
		case res.Failure != nil:
			b.failQuery(q, res.Failure)
		case complete != nil:
			complete(res)
		default:
		}
	}()

	b.teardownQuery(ctx, q, client, ps)
	<-pumpDone
}

func (b *Bridge) turnField(q *QueryContext, key string) any {
	q.mu.Lock()
	defer q.mu.Unlock()

	return q.turnOutput[key]
}

// finishAborted ends an aborted query; its final snapshot was committed by the abort itself.
func (b *Bridge) finishAborted(q *QueryContext) {
	b.debugf("provider: abort detected")
	q.mu.Lock()
	defer q.mu.Unlock()

	q.heldRateLimit = nil
	if q.currentPiStream == nil || q.turnOutput == nil {
		return
	}

	q.turnOutput["stopReason"] = stopAborted
	q.turnOutput["errorMessage"] = errOperationAborted.Error()
	q.endStreamLocked(map[string]any{keyType: kindError, keyReason: stopAborted, kindError: value.Clone(q.turnOutput)})
}

// failQuery ends a query with one error event, keeping its progress as dirty.
func (b *Bridge) failQuery(q *QueryContext, failure error) {
	b.debugf("provider: query error, error=%v", failure)
	q.mu.Lock()
	commit := q.commitRecording
	q.mu.Unlock()

	if commit != nil {
		commit(true)
	}

	q.mu.Lock()

	ps := q.promptStream
	if q.turnOutput != nil && q.currentPiStream != nil {
		q.turnOutput["stopReason"] = kindError
		// Prefer the cause consumeQuery recorded off the result itself.
		if q.turnOutput["errorMessage"] == nil {
			q.turnOutput["errorMessage"] = failure.Error()
		}
	}
	q.mu.Unlock()

	if ps != nil {
		ps.Fail(failure)
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	if q.currentPiStream != nil && q.turnOutput != nil {
		q.endStreamLocked(map[string]any{keyType: kindError, keyReason: kindError, kindError: value.Clone(q.turnOutput)})
	}
}

// teardownQuery releases everything waiting on the dead subprocess.
func (b *Bridge) teardownQuery(ctx context.Context, q *QueryContext, client ccproto.Client, ps *PromptStream) {
	if ps != nil {
		ps.Fail(errQueryEnded)
	}

	q.mu.Lock()
	if q.promptStream == ps {
		q.promptStream = nil
	}

	own := q.activeQuery == client || q.activeQuery == nil
	if own {
		q.activeQuery = nil
	}
	q.mu.Unlock()

	if own {
		q.releasePendingToolCalls("Query ended")
		b.unregisterContext(q)
	}

	closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeTimeout)
	defer cancel()

	err := client.Close(closeCtx)
	if err != nil {
		b.debugf("provider: closing Claude Code: %v", err)
	}
}

// killClient interrupts and then closes, even after ctx is cancelled. Interrupt alone lets the API call finish.
func (b *Bridge) killClient(ctx context.Context, client ccproto.Client) {
	if client == nil {
		return
	}

	go func() {
		defer b.recoverHandler("killClient interrupt")

		killCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeTimeout)
		defer cancel()

		_, _ = client.Interrupt(killCtx) // the query may have ended already
	}()
	go func() {
		defer b.recoverHandler("killClient close")

		killCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeTimeout)
		defer cancel()

		_ = client.Close(killCtx) // nothing to do if close fails during teardown
	}()
}
