package bridge

import (
	"context"
	"fmt"
	"runtime/debug"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/ccproto"
)

// Goroutines of one query (port of index.ts consumeQuery and the lifecycle around it):
//   - the consume goroutine (runConsume) is the only reader of client.Frames() and
//     the only caller of the stream processors; it also tears the query down;
//   - the writer goroutine (pumpPrompt) is the only caller of client.WriteUser and
//     EndInput, fed by the PromptStream;
//   - MCP handler goroutines (toolCallHandler) are started by the client and park
//     on a per-call channel until deliverToolResults or releasePendingToolCalls
//     answers them.
// Locks: q.mu guards QueryContext state and is never held across Push, Notify, WriteUser, a channel operation or a call
// that takes Bridge.mu.

// pumpPrompt is the writer goroutine: it moves the prompt stream's messages to Claude Code's stdin and closes stdin
// when the stream ends. A write error fails the stream so every in-flight Push settles.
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

// runConsume runs a query to its end on the calling goroutine (start it with go): the writer goroutine, the frame loop,
// the failure or abort outcome, then the teardown that releases every parked handler. complete runs for a normal end
// only (nil is fine). A panic anywhere becomes the query's failure, never escapes.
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

// finishAborted ends an aborted query; its final snapshot was committed by the abort itself. A turn whose stream
// already ended was returned to pi and is left alone.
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
	q.endStreamLocked(map[string]any{keyType: kindError, keyReason: stopAborted, kindError: deepCopy(q.turnOutput)})
}

// failQuery ends a failed query with exactly one error event on the open stream, after committing its progress dirty:
// the next turn compares content and keeps what still matches. A turn whose stream already ended is left unchanged
// (issue #181).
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
		q.endStreamLocked(map[string]any{keyType: kindError, keyReason: kindError, kindError: deepCopy(q.turnOutput)})
	}
}

// teardownQuery settles whatever the dead subprocess would leave awaiting: the prompt stream's acks, the parked
// handlers, the routing entry; then it closes the client. A later query that claimed q keeps what it claimed.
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
		b.endWebCalls(q, "Claude Code ended before the web tool returned")
		b.unregisterContext(q)
	}

	closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeTimeout)
	defer cancel()

	err := client.Close(closeCtx)
	if err != nil {
		b.debugf("provider: closing Claude Code: %v", err)
	}
}

// killClient stops the subprocess, outliving ctx so a cancelled call still kills it: interrupt asks the CLI to stop
// gracefully and close kills it; both are needed, interrupt alone lets the current API call finish.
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
