package bridge

import (
	"slices"
	"strings"
)

// Every function here that takes a *QueryContext locks q.mu itself, once, and calls only *Locked helpers underneath.
// Pushing to a ModelEventStream never blocks, so events are pushed under the lock.

// processAssistantMessage maps a complete assistant frame. It is the content path when no stream events preceded it
// (first message after a tool result) and when a stalled stream is retried without streaming, which arrives as one
// message under a new id. It keeps the stream lifecycle of processStreamEvent, ending on tool_use.
//
//nolint:cyclop // port of the reference; its control flow stays comparable
func (b *Bridge) processAssistantMessage(q *QueryContext, frame map[string]any) {
	defer b.recoverFrame("processAssistantMessage")

	q.mu.Lock()
	defer q.mu.Unlock()

	msg := obj(frame[keyMessage])

	content, ok := msg[keyContent].([]any)
	if !ok || q.turnOutput == nil {
		return
	}
	// Claude Code reports API failures and its own notices as a <synthetic> assistant message: a report, not model
	// output. Keep the wording on the failed turn (the error event carries it) but emit no events, so the turn still
	// reads as a call that produced no output. Issue #162.
	if msg[keyModel] == modelSynthetic {
		b.keepSyntheticLocked(q, msg, content)

		return
	}

	id := str(msg["id"])
	if !b.acceptFallbackLocked(q, id) {
		return
	}
	// Later blocks of the same id continue the message rather than starting it over (the SDK hands a fallback over one
	// block per message).
	if id != q.turnStreamMessageID {
		q.turnStreamMessageID = id
		if id != "" && !slices.Contains(q.turnAssistantIDs, id) {
			q.turnAssistantIDs = append(q.turnAssistantIDs, id)
		}

		q.turnToolCallIDs = []string{}
	}

	types := make([]string, 0, len(content))
	for _, raw := range content {
		types = append(types, str(obj(raw)[keyType]))
	}

	b.debugf("processAssistantMessage fallback: %d blocks, types=%s", len(content), strings.Join(types, ","))

	for _, raw := range content {
		b.emitFallbackBlockLocked(q, id, obj(raw))
	}

	if u := obj(msg["usage"]); u != nil {
		b.recordUsage(q.turnOutput, parseSdkUsage(u), q.model)
	}

	if q.turnSawToolCall && q.currentPiStream != nil {
		b.endOnToolUseLocked(q)
	}
}

// acceptFallbackLocked reports whether the assistant message id is new content, and notes it as the turn's
// non-streaming fallback. The caller holds q.mu.
func (b *Bridge) acceptFallbackLocked(q *QueryContext, id string) bool {
	if !q.turnSawStreamEvent || (id != "" && id == q.turnFallbackMessageID) {
		return true
	}

	// Same id was already delivered; a new id is CC's non-streaming fallback. Deliberately delivered even if the stream
	// stopped, at the risk of
	// duplication if CC renumbers it.
	if id == "" || q.turnStreamMessageID == "" || id == q.turnStreamMessageID {
		return false
	}

	if q.turnStreamOpen {
		b.dropAbandonedStreamBlocksLocked(q, "non-streaming fallback "+id)
	}

	q.turnFallbackMessageID = id

	return true
}

// keepSyntheticLocked keeps the text of a <synthetic> report on the turn without emitting events. The caller holds
// q.mu.
func (b *Bridge) keepSyntheticLocked(q *QueryContext, msg map[string]any, content []any) {
	if q.turnSawStreamEvent && q.turnStreamOpen {
		b.dropAbandonedStreamBlocksLocked(q, "synthetic failure report")
	}

	b.debugf("processAssistantMessage: <synthetic> message, keeping %d block(s) off the stream", len(content))

	for _, raw := range content {
		block := obj(raw)
		if block[keyType] == kindText && str(block[kindText]) != "" {
			q.addBlockLocked(map[string]any{keyType: kindText, kindText: block[kindText]})
		} else {
			b.debugf("processAssistantMessage: unhandled <synthetic> block type %v", block[keyType])
		}
	}

	if u := obj(msg["usage"]); u != nil {
		b.recordUsage(q.turnOutput, parseSdkUsage(u), q.model)
	}
}

// emitFallbackBlockLocked delivers one block of a non-streaming message as the events a stream would have produced. The
// caller holds q.mu.
func (b *Bridge) emitFallbackBlockLocked(q *QueryContext, id string, block map[string]any) {
	switch block[keyType] {
	case kindText:
		text := str(block[kindText])
		if text == "" {
			return
		}

		q.ensureTurnStartedLocked()
		idx := q.addBlockLocked(map[string]any{keyType: kindText, kindText: text})
		q.emitLocked("text_start", idx, nil)
		q.emitLocked("text_delta", idx, map[string]any{keyDelta: text})
		q.emitLocked("text_end", idx, map[string]any{keyContent: text})
	case kindThinking:
		thinking := str(block[kindThinking])

		q.ensureTurnStartedLocked()
		idx := q.addBlockLocked(
			map[string]any{keyType: kindThinking, kindThinking: thinking, keyThinkingSignature: str(block["signature"])},
		)
		q.emitLocked("thinking_start", idx, nil)

		if thinking != "" {
			q.emitLocked("thinking_delta", idx, map[string]any{keyDelta: thinking})
		}

		q.emitLocked("thinking_end", idx, map[string]any{keyContent: thinking})
	case kindToolUse:
		b.emitFallbackToolCallLocked(q, id, block)
	default:
		b.debugf("processAssistantMessage: unhandled block type %v", block[keyType])
	}
}

// emitFallbackToolCallLocked delivers a tool_use block of a non-streaming message. The caller holds q.mu.
func (b *Bridge) emitFallbackToolCallLocked(q *QueryContext, id string, block map[string]any) {
	piName, ok := q.piToolNameLocked(id, block)
	if !ok {
		b.debugf(
			"processAssistantMessage: skipping tool_use for %s [%s], not shown to pi: CC rejects it and retries, or runs "+
				"it itself (a web call after a pi tool call)",
			str(block[keyName]),
			str(block["id"]),
		)

		return
	}

	q.ensureTurnStartedLocked()
	q.turnSawToolCall = true
	q.turnToolCallIDs = append(q.turnToolCallIDs, str(block["id"]))
	idx := q.addBlockLocked(map[string]any{
		keyType: kindToolCall, "id": block["id"], keyName: piName, keyArguments: mapToolArgs(piName, obj(block[keyInput])),
	})
	q.emitLocked("toolcall_start", idx, nil)
	q.emitLocked("toolcall_end", idx, map[string]any{kindToolCall: deepCopy(q.blocksLocked()[idx])})
}
