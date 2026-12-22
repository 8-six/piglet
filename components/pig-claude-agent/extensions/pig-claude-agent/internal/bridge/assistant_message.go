package bridge

import (
	"fmt"
	"slices"
	"strings"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/trace"
)

// processAssistantMessage maps a complete assistant frame.
func (b *Bridge) processAssistantMessage(q *QueryContext, frame map[string]any) { //nolint:cyclop
	defer b.recoverFrame("processAssistantMessage")

	q.mu.Lock()
	defer q.mu.Unlock()

	msg := obj(frame[keyMessage])

	content, ok := msg[keyContent].([]any)
	if !ok || q.turnOutput == nil {
		return
	}
	// Claude Code reports API failures and its own notices as a <synthetic> assistant message: a report, not model
	// output.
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
		b.emitFallbackBlockLocked(q, obj(raw))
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

	// Same id was already delivered; a new id is CC's non-streaming fallback.
	if id == "" || q.turnStreamMessageID == "" || id == q.turnStreamMessageID {
		return false
	}

	if q.turnStreamOpen {
		b.dropAbandonedStreamBlocksLocked(q, "non-streaming fallback "+id)
	}

	q.turnFallbackMessageID = id

	return true
}

// keepSyntheticLocked keeps the text of a <synthetic> report on the turn without emitting events.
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

// emitFallbackBlockLocked delivers one block of a non-streaming message as the events a stream would have produced.
func (b *Bridge) emitFallbackBlockLocked(q *QueryContext, block map[string]any) {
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
		b.emitFallbackToolCallLocked(q, block)
	default:
		b.debugf("processAssistantMessage: unhandled block type %v", block[keyType])
	}
}

// emitFallbackToolCallLocked delivers a tool_use block of a non-streaming message. The caller holds q.mu.
func (b *Bridge) emitFallbackToolCallLocked(q *QueryContext, block map[string]any) {
	piName, ok := piToolNameFor(str(block[keyName]), q.customToolNameToPi)
	if !ok {
		b.debugf(
			"processAssistantMessage: skipping tool_use for %s [%s], not shown to pi: CC rejects it and retries",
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

// recordUsage applies one usage frame and logs the same debug line at every call site.
func (b *Bridge) recordUsage(output map[string]any, usage SdkUsage, model map[string]any) {
	report := updateUsage(output, usage, model)
	u := obj(output["usage"])

	reasoning := ""
	if report.Reasoning != nil {
		reasoning = fmt.Sprintf(" reasoning=%d", *report.Reasoning)
	}

	b.debugf(
		"usage: in=%v out=%v cacheRead=%v cacheWrite=%v total=%v%s cachePct=%d%% model=%v",
		u[keyInput], u[keyOutput], u[keyCacheRead], u[keyCacheWrite], u["totalTokens"], reasoning, report.CachePct,
		model["id"],
	)

	if trace.Enabled() {
		trace.Event("usage", map[string]any{
			keyModel: model["id"], keyInput: u[keyInput], keyOutput: u[keyOutput],
			keyCacheRead: u[keyCacheRead], keyCacheWrite: u[keyCacheWrite], "cacheWrite1h": u["cacheWrite1h"],
		})
	}
}

// logServedContextWindow logs the context window an SDK result message says was served, which can differ from the one
// pi registered (issue #18).
func (b *Bridge) logServedContextWindow(label string, frame, model map[string]any) {
	usage := obj(frame["modelUsage"])

	keys := make([]string, 0, len(usage))
	for k := range usage {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	show := func(v any) any {
		if v == nil {
			return "?"
		}

		return v
	}
	for _, k := range keys {
		v := obj(usage[k])
		b.debugf("%s: served contextWindow=%v maxOutputTokens=%v servedModel=%s registered=%v",
			label, show(v["contextWindow"]), show(v["maxOutputTokens"]), k, model["contextWindow"])
	}
}
