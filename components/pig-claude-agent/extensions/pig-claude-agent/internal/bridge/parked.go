package bridge

import (
	"context"
	"fmt"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/ccproto"
	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/convert"
)

// parkedCall is what a call's tool results say about the queries parked at a tool boundary.
type parkedCall struct {
	// query is the parked query the results answer, nil when none.
	query   *QueryContext
	results []convert.McpResult
	// rewritten: a parked query was discarded because pi rewrote its history under it.
	rewritten bool
	// failure is the stream to return when the history could not be checked.
	failure *sdk.ModelEventStream
}

// findParkedQuery finds the parked query this call's tool results answer.
func (b *Bridge) findParkedQuery(ctx context.Context, call *streamCall) parkedCall {
	var parked parkedCall

	if len(b.liveContexts()) > 0 {
		parked.results, _ = convert.ExtractAllToolResults(call.messages)
		if len(parked.results) > 0 {
			parked.query = b.contextForToolResults(parked.results, call.piSessionID)
		}
	}

	// The staleness mark is per pi session: a subagent's compaction must not discard the parent's parked query, and
	// vice versa.
	if parked.query == nil {
		return parked
	}

	reason, err := b.divergenceReason(parked.query, call.messages)
	if err != nil {
		// A history that can't be checked can't continue the query either.
		b.discardRewrittenQuery(ctx, parked.query, discardedQueryReason)

		parked.failure = errorStream(call.model, err.Error())

		return parked
	}

	if reason != "" {
		b.debugf("provider: discarding parked query: %s", reason)
		b.discardRewrittenQuery(ctx, parked.query, discardedQueryReason)

		parked.query = nil
		parked.rewritten = true
	}

	return parked
}

// divergenceReason says why a parked query no longer matches pi's history, "" when it still does.
func (b *Bridge) divergenceReason(q *QueryContext, messages []map[string]any) (string, error) {
	if b.contextStale(q) {
		return "rewrite-event", nil
	}

	div, err := q.recording.Divergence(nonSystem(messages))
	if err != nil {
		return "", err
	}

	switch {
	case div.Duplicate:
		return "history-diverged at a duplicate record", nil
	case div.Diverged:
		return fmt.Sprintf("history-diverged at message %d", div.Index), nil
	default:
		return "", nil
	}
}

// deliverToParked hands this turn's tool results to the parked query that owns them, with the steer pi injected
// alongside, and returns the stream the query continues on.
func (b *Bridge) deliverToParked(ctx context.Context, call *streamCall, parked parkedCall) *sdk.ModelEventStream {
	resultCtx, allResults := parked.query, parked.results

	// User messages (steer or follow-up) pi injected during the active query, appended alongside the tool result.
	var steer []any

	if call.lastRole() == kindUser {
		var err error

		steer, err = b.steerBlocks(call.messages)
		if err != nil {
			return errorStream(call.model, err.Error())
		}
	}

	b.claimCurrentPiStream(call.stream, "tool-result", resultCtx)
	resultCtx.resetTurnState(call.model)
	resultCtx.mu.Lock()
	bind := resultCtx.bindRunSignal
	resultCtx.mu.Unlock()

	if bind != nil {
		bind(ctx, call.stream)
	}

	b.reportHeldRateLimit(resultCtx)
	// A rewrite that armed the mark after this query parked gets copied here, though markRebuildForSession usually
	// reaches it directly.
	b.armContextIfRewritten(resultCtx)
	// Delivery is detached because the steer must reach Claude Code's stdin before the tool result does
	// (deliverToolResults), while the provider still returns its stream synchronously.
	b.queries.Go(func() {
		defer b.recoverHandler("deliverToolResults")

		b.deliverToolResults(
			context.WithoutCancel(ctx), call.host, resultCtx, allResults, steer, nonSystem(call.messages),
		)
	})

	return call.stream
}

// completeQuery is the normal end of a query: record what the turn emitted, commit the recording, save it once the
// child exits, then finish the stream.
func (b *Bridge) completeQuery(
	q *QueryContext,
	client ccproto.Client,
	syncResult SyncResult,
	res consumeResult,
	commit func(bool),
	persist func() error,
) {
	if captured := res.CapturedSessionID; captured != "" && captured != syncResult.TargetSessionID {
		//nolint:err113,staticcheck // the user sees this text as the reference words it, so it stays unwrapped
		err := fmt.Errorf("Claude Code initialized unexpected session %s; expected %s", captured, syncResult.TargetSessionID)
		b.debugf("provider: %v", err)
		b.failStream(q, err)

		return
	}

	q.mu.Lock()
	if q.currentPiStream != nil {
		b.recordAssistantEmissionLocked(q)
	}

	sawResult := q.sawResult
	q.mu.Unlock()
	commit(!sawResult)
	// Completion waits for the save, so a failed one ends the turn with it.
	closeCtx, cancel := context.WithTimeout(context.Background(), closeTimeout)
	_ = client.Close(closeCtx) // nothing to do if close fails during teardown

	cancel()

	err := persist()
	if err != nil {
		b.debugf("provider: saving session state failed: %v", err)
		b.failStream(q, err)

		return
	}

	q.mu.Lock()
	if q.activeQuery == client {
		b.debugf("provider: clearing activeQuery before final stream completion")

		q.activeQuery = nil
	}

	stopReason, _ := q.turnOutput["stopReason"].(string)
	q.mu.Unlock()
	b.unregisterContext(q)
	b.finalizeCurrentStream(q, stopReason)
	b.debugf("query-end: outcome=complete ccSession=%s", short(syncResult.TargetSessionID))
}

// failStream ends the live pi stream with a query failure, leaving a turn whose stream already ended unchanged.
func (b *Bridge) failStream(q *QueryContext, failure error) {
	q.mu.Lock()
	defer q.mu.Unlock()

	q.activeQuery = nil
	if q.turnOutput != nil && q.currentPiStream != nil {
		q.turnOutput["stopReason"] = kindError
		if q.turnOutput["errorMessage"] == nil {
			q.turnOutput["errorMessage"] = failure.Error()
		}

		q.endStreamLocked(map[string]any{keyType: kindError, keyReason: kindError, kindError: deepCopy(q.turnOutput)})
	}
}
