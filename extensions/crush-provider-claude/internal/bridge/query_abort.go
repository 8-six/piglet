package bridge

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sync"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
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

// newRunBinder returns the binder for q.bindRunSignal and the unbind that ends it. A later run continuing q from a tool
// result brings its own context; only the latest is bound. Its abort counts only while that run's stream is live: hosts
// that cancel each request's context after it ends would otherwise kill the query parked at the next tool call. owner
// is the opening run's context, already wired to onAbort by the caller.
func (b *Bridge) newRunBinder(
	owner context.Context, q *QueryContext, onAbort func(),
) (bind func(ctx context.Context, runStream *sdk.ModelEventStream), unbind func()) {
	// bind runs on the provider-call goroutine, unbind at teardown. mu is held across a whole bind, and closed keeps a
	// bind that loses the race to unbind from registering.
	var (
		mu   sync.Mutex
		stop func() bool
	)

	closed := false
	stopLocked := func() {
		if stop != nil {
			stop()
			stop = nil
		}
	}
	unbind = func() {
		mu.Lock()
		defer mu.Unlock()

		closed = true

		stopLocked()
	}
	bind = func(ctx context.Context, runStream *sdk.ModelEventStream) {
		onRunAbort := func() {
			q.mu.Lock()
			_, ended := q.completedStreams[runStream]
			q.mu.Unlock()

			if !ended {
				onAbort()
			}
		}

		mu.Lock()
		stopLocked()

		if closed || ctx == nil || ctx == owner {
			mu.Unlock()

			return
		}

		if ctx.Err() == nil {
			stop = context.AfterFunc(ctx, onRunAbort)
			mu.Unlock()

			return
		}
		mu.Unlock()
		onRunAbort()
	}

	return bind, unbind
}

// drainForAbort settles everything that would otherwise be left awaiting a subprocess about to be killed: an in-flight
// prompt-stream Push would hang forever and take tool-result delivery with it.
func (b *Bridge) drainForAbort(q *QueryContext) {
	q.mu.Lock()
	ps := q.promptStream
	q.mu.Unlock()

	if ps != nil {
		ps.Fail(errOperationAborted)
	}

	q.releasePendingToolCalls(errOperationAborted.Error())
	b.endWebCalls(q, errOperationAborted.Error())
}

// discardRewrittenQuery drops a Claude Code query parked at a tool boundary whose conversation pi has since rewritten
// or replaced (/compact, tree navigation, a history edit, a fresh prompt from the same session; issue #101). Its
// progress is committed first, dirty, so the next sync keeps whatever still matches. Delivering the tool result into it
// would hand Claude Code the context pi just shrank; the caller takes the fresh-query path instead, where the sync
// imports pi's current history, this tool result included. reason is what the parked handlers are answered with.
func (b *Bridge) discardRewrittenQuery(ctx context.Context, q *QueryContext, reason string) {
	q.mu.Lock()
	commit := q.commitRecording
	q.mu.Unlock()

	if commit != nil {
		commit(true)
	}

	q.mu.Lock()
	discarded := q.activeQuery
	q.activeQuery = nil
	q.abandoned = true
	q.turnToolCallIDs = []string{}
	ps := q.promptStream
	q.promptStream = nil
	q.releaseHoldLocked()
	q.mu.Unlock()

	b.mu.Lock()
	// Leaving the routing set stops this result coming straight back here.
	delete(b.contexts, q)

	if q.piSessionID != "" {
		delete(b.historyRewritten, q.piSessionID)
	}
	b.mu.Unlock()

	if ps != nil {
		ps.Fail(errConversationEdit)
	}
	// Settle the parked handlers before killing the CLI: one left awaiting a dead subprocess never settles.
	q.releasePendingToolCalls(reason)
	b.endWebCalls(q, reason)
	b.killClient(ctx, discarded)
	q.mu.Lock()
	if q.currentPiStream != nil && q.turnOutput != nil {
		q.turnOutput["stopReason"] = kindError
		q.turnOutput["errorMessage"] = "Conversation replaced"
		q.endStreamLocked(map[string]any{keyType: kindError, keyReason: kindError, kindError: deepCopy(q.turnOutput)})
	}
	q.mu.Unlock()
	b.debugf("provider: discarded parked query; its recorded prefix remains available for a fork")
}

func newUUID() string {
	var u [16]byte

	_, _ = rand.Read(u[:]) // crypto/rand.Read never returns an error
	u[uuidVersionByte] = u[uuidVersionByte]&uuidVersionMask | uuidVersion4
	u[uuidVariantByte] = u[uuidVariantByte]&uuidVariantMask | uuidVariantRFC4122
	h := hex.EncodeToString(u[:])

	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// Bit masks that keep the free bits of the UUID version and variant bytes.
const (
	uuidVersionMask = 0x0f
	uuidVariantMask = 0x3f
)
