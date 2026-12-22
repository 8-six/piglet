package bridge

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"slices"
	"sync"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/convert"
)

// liveContexts are the queries in the routing set.
func (b *Bridge) liveContexts() []*QueryContext {
	b.mu.Lock()
	defer b.mu.Unlock()

	live := make([]*QueryContext, 0, len(b.contexts))
	for c := range b.contexts {
		live = append(live, c)
	}

	return live
}

// hasActiveQuery reports whether any registered query still has a Claude Code process.
func (b *Bridge) hasActiveQuery() bool {
	for _, c := range b.liveContexts() {
		c.mu.Lock()
		active := c.activeQuery != nil
		c.mu.Unlock()

		if active {
			return true
		}
	}

	return false
}

func (b *Bridge) contextStale(q *QueryContext) bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	return q.historyStale
}

// armContextIfRewritten copies the session's rewrite mark onto q.
func (b *Bridge) armContextIfRewritten(q *QueryContext) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if _, ok := b.historyRewritten[q.piSessionID]; ok && !q.historyStale && q.piSessionID != "" {
		q.historyStale = true
	}
}

func (b *Bridge) hasRewriteMark(piSessionID string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	_, ok := b.historyRewritten[piSessionID]

	return ok && piSessionID != ""
}

func (b *Bridge) clearRewriteMark(piSessionID string) {
	if piSessionID == "" {
		return
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	delete(b.historyRewritten, piSessionID)
}

// newRunBinder returns the binder for q.bindRunSignal and the unbind that ends it.
func (b *Bridge) newRunBinder(
	owner context.Context, q *QueryContext, onAbort func(),
) (bind func(ctx context.Context, runStream *sdk.ModelEventStream), unbind func()) {
	// bind runs on the provider-call goroutine, unbind at teardown.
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
}

// discardRewrittenQuery drops a Claude Code query parked at a tool boundary whose conversation pi has since rewritten
// or replaced (/compact, tree navigation, a history edit, a fresh prompt from the same session; issue #101).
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

func (b *Bridge) registerContext(q *QueryContext) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.contexts[q] = struct{}{}
}

func (b *Bridge) unregisterContext(q *QueryContext) {
	b.mu.Lock()
	defer b.mu.Unlock()

	delete(b.contexts, q)
}

// contextForToolResults finds the parked query of this pi session that a turn's results answer, by the tool call ids it
// parked, queued or emitted.
func (b *Bridge) contextForToolResults(results []convert.McpResult, piSessionID string) *QueryContext {
	b.mu.Lock()

	live := make([]*QueryContext, 0, len(b.contexts))
	for c := range b.contexts {
		if c.piSessionID == piSessionID {
			live = append(live, c)
		}
	}
	b.mu.Unlock()

	for _, r := range results {
		id := r.ToolCallID
		if id == "" {
			continue
		}

		for _, c := range live {
			if c.ownsToolCall(id) {
				return c
			}
		}
	}

	return nil
}

func (q *QueryContext) ownsToolCall(id string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()

	if _, ok := q.pendingToolCalls[id]; ok {
		return true
	}

	if _, ok := q.pendingResults[id]; ok {
		return true
	}

	return slices.Contains(q.turnToolCallIDs, id)
}
