package bridge

import (
	"encoding/json"
	"fmt"
	"maps"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/trace"
)

// Every function here that takes a *QueryContext locks q.mu itself, once, and calls only *Locked helpers underneath.
// Pushing to a ModelEventStream never blocks, so events are pushed under the lock.

func mapStopReason(s string) string {
	switch s {
	case kindToolUse:
		return kindToolUseCamel
	case "max_tokens":
		return stopLength
	}

	return stopStop
}

// parsePartialJSON returns the decoded object, or nil when s is empty or not a JSON object.
func parsePartialJSON(s string) map[string]any {
	if s == "" {
		return nil
	}

	var m map[string]any

	err := json.Unmarshal([]byte(s), &m)
	if err != nil {
		return nil
	}

	return m
}

// deepCopy copies the JSON-shaped values assistant messages are made of. Events carry copies because the SDK marshals
// them asynchronously while the message keeps mutating. Strings are shared, so a copy costs the turn's blocks and keys,
// not its text. shortcut: every event copies the whole turn so far, O(events x blocks); share immutable blocks if long
// turns show up in profiles.
func deepCopy(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, e := range t {
			out[k] = deepCopy(e)
		}

		return out
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = deepCopy(e)
		}

		return out
	}

	return v
}

// typed returns v as a T, or T's zero value when v holds something else.
func typed[T any](v any) T {
	t, ok := v.(T)
	if !ok {
		var zero T

		return zero
	}

	return t
}

func obj(v any) map[string]any { return typed[map[string]any](v) }

func str(v any) string { return typed[string](v) }

func list(v any) []any { return typed[[]any](v) }

// markStreamComplete records that stream got its terminal event. The caller holds q.mu.
func (q *QueryContext) markStreamComplete(stream *sdk.ModelEventStream) {
	if stream == nil {
		return
	}

	if q.completedStreams == nil {
		q.completedStreams = map[*sdk.ModelEventStream]struct{}{}
	}

	q.completedStreams[stream] = struct{}{}
}

// recoverFrame keeps a panic from malformed input out of a long-lived process.
func (b *Bridge) recoverFrame(what string) {
	if r := recover(); r != nil {
		b.debugf("%s: recovered from panic: %v\n%s", what, r, debug.Stack())
	}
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

// claimCurrentPiStream makes stream the one events go to, warning when it replaces a stream that never got its terminal
// event.
func (b *Bridge) claimCurrentPiStream(stream *sdk.ModelEventStream, label string, q *QueryContext) {
	q.mu.Lock()
	defer q.mu.Unlock()

	if q.currentPiStream != nil {
		if _, done := q.completedStreams[q.currentPiStream]; !done {
			b.debugf(
				"WARNING: currentPiStream overwritten before terminal event (%s); activeQuery=%t pendingHandlers=%d",
				label,
				q.activeQuery != nil,
				len(q.pendingToolCalls),
			)
		}
	}

	q.currentPiStream = stream
}

// pushLocked pushes an event carrying a deep copy of the turn so far.
func (q *QueryContext) pushLocked(event map[string]any) {
	event["partial"] = deepCopy(q.turnOutput)
	q.currentPiStream.Push(event)
}

func (q *QueryContext) ensureTurnStartedLocked() {
	if !q.turnStarted && q.currentPiStream != nil && q.turnOutput != nil {
		q.pushLocked(map[string]any{keyType: "start"})
		q.turnStarted = true
	}
}

// endStreamLocked pushes the terminal event and detaches the stream. Push after a terminal event is dropped by the SDK,
// so there is no separate end call.
func (q *QueryContext) endStreamLocked(event map[string]any) {
	stream := q.currentPiStream
	stream.Push(event)
	q.markStreamComplete(stream)
	q.currentPiStream = nil
}

// finalizeCurrentStream ends the turn's stream: an error event when the turn failed, otherwise done, recording the
// emitted assistant first. The events carry copies, so a later change to turnOutput cannot rewrite what pi already
// received.
func (b *Bridge) finalizeCurrentStream(q *QueryContext, stopReason string) {
	q.mu.Lock()
	defer q.mu.Unlock()

	if q.currentPiStream == nil || q.turnOutput == nil {
		return
	}

	shown, err := json.Marshal(struct {
		StopReason any `json:"stopReason,omitempty"`
		Error      any `json:"error,omitempty"`
	}{q.turnOutput["stopReason"], q.turnOutput["errorMessage"]})
	if err != nil {
		shown = []byte(err.Error())
	}

	b.debugf("provider: finalizeCurrentStream called, stopReason=%s, turnOutput=%s", stopReason, shown)
	q.ensureTurnStartedLocked()

	if q.turnOutput["stopReason"] == kindError {
		q.endStreamLocked(map[string]any{keyType: kindError, keyReason: kindError, kindError: deepCopy(q.turnOutput)})

		return
	}

	reason := stopStop
	if stopReason == stopLength {
		reason = stopLength
	}

	b.recordAssistantEmissionLocked(q)
	q.endStreamLocked(map[string]any{keyType: eventDone, keyReason: reason, keyMessage: deepCopy(q.turnOutput)})
}

// endOnToolUseLocked ends the pi stream on a completed tool call; the MCP handler blocks Claude Code until pi delivers
// the result on its next call. A web call is registered first, so the pi tool that waits for Claude Code's answer finds
// it. The caller holds q.mu.
func (b *Bridge) endOnToolUseLocked(q *QueryContext) {
	q.turnOutput["stopReason"] = kindToolUseCamel
	b.expectWebCallsLocked(q)
	b.recordAssistantEmissionLocked(q)
	q.endStreamLocked(map[string]any{keyType: eventDone, keyReason: kindToolUseCamel, keyMessage: deepCopy(q.turnOutput)})
}

func (q *QueryContext) blocksLocked() []any {
	return list(q.turnOutput[keyContent])
}

// addBlockLocked appends block and returns its content index.
func (q *QueryContext) addBlockLocked(block map[string]any) int {
	blocks := append(q.blocksLocked(), block)
	q.turnOutput[keyContent] = blocks

	return len(blocks) - 1
}

func (q *QueryContext) toolCallIDsLocked() []string {
	ids := []string{}

	for _, b := range q.blocksLocked() {
		if m := obj(b); m[keyType] == kindToolCall {
			ids = append(ids, str(m["id"]))
		}
	}

	return ids
}

func (q *QueryContext) sawToolCallLocked() bool {
	return len(q.toolCallIDsLocked()) > 0
}

// emitLocked pushes a content event. A nil stream is skipped, as the TypeScript's optional chaining does in the
// fallback path.
func (q *QueryContext) emitLocked(typ string, index int, extra map[string]any) {
	if q.currentPiStream == nil {
		return
	}

	event := map[string]any{keyType: typ, "contentIndex": index}
	maps.Copy(event, extra)

	q.pushLocked(event)
}

// processStreamEvent maps one stream_event frame to pi events. On message_stop after a completed tool call it ends the
// pi stream so pi can run the tool.
func (b *Bridge) processStreamEvent(q *QueryContext, frame map[string]any) {
	defer b.recoverFrame("processStreamEvent")

	q.mu.Lock()
	defer q.mu.Unlock()

	if q.currentPiStream == nil || q.turnOutput == nil {
		return
	}

	q.turnSawStreamEvent = true
	event := obj(frame["event"])
	typ := str(event[keyType])

	switch typ {
	case "message_start":
		b.streamMessageStartLocked(q, obj(event[keyMessage]))
	case "content_block_start":
		b.streamBlockStartLocked(q, event)
	case "content_block_delta":
		b.streamBlockDeltaLocked(q, event)
	case "content_block_stop":
		b.streamBlockStopLocked(q, event)
	case "message_delta":
		b.streamMessageDeltaLocked(q, event)
	case "message_stop":
		b.streamMessageStopLocked(q)
	case "ping":
		// Keep-alive: nothing to map.
	default:
		b.debugf("processStreamEvent: unhandled event type %v", event[keyType])
	}
}

// streamMessageDeltaLocked records the stop reason and usage of a message. The caller holds q.mu.
func (b *Bridge) streamMessageDeltaLocked(q *QueryContext, event map[string]any) {
	q.turnOutput["stopReason"] = mapStopReason(str(obj(event[keyDelta])["stop_reason"]))
	if u := obj(event["usage"]); u != nil {
		b.recordUsage(q.turnOutput, parseSdkUsage(u), q.model)
	}
}

// streamMessageStopLocked closes a message, ending the pi stream when it held a completed tool call. The caller holds
// q.mu.
func (b *Bridge) streamMessageStopLocked(q *QueryContext) {
	b.dropUnfinishedStreamBlocksLocked(q, "message_stop for "+q.turnStreamMessageID)

	q.turnStreamOpen = false
	if q.turnSawToolCall {
		// The SDK still yields an assistant message for this turn; the caller skips it because the stream is gone.
		b.endOnToolUseLocked(q)
	}
}

// streamMessageStartLocked opens a new API message. The caller holds q.mu.
func (b *Bridge) streamMessageStartLocked(q *QueryContext, msg map[string]any) {
	// Still open from an earlier message_start: Claude Code gave up on that
	// stream and is retrying it. Its blocks were never completed.
	if q.turnStreamOpen {
		b.dropAbandonedStreamBlocksLocked(q, fmt.Sprintf("restreamed as %v", msg["id"]))
	}

	q.turnToolCallIDs = []string{}

	q.turnStreamMessageID = str(msg["id"])
	if id := q.turnStreamMessageID; id != "" && !slices.Contains(q.turnAssistantIDs, id) {
		q.turnAssistantIDs = append(q.turnAssistantIDs, id)
	}

	q.turnStreamOpen = true

	q.turnStreamBlockStart = len(q.blocksLocked())
	if u := obj(msg["usage"]); u != nil {
		b.recordUsage(q.turnOutput, parseSdkUsage(u), q.model)
	}
}

// streamBlockStartLocked opens a content block in the pi message. The caller holds q.mu.
func (b *Bridge) streamBlockStartLocked(q *QueryContext, event map[string]any) {
	q.ensureTurnStartedLocked()

	cb := obj(event["content_block"])
	switch str(cb[keyType]) {
	case kindText:
		block := withIndex(map[string]any{keyType: kindText, kindText: ""}, event)
		q.emitLocked("text_start", q.addBlockLocked(block), nil)
	case kindThinking:
		block := withIndex(map[string]any{keyType: kindThinking, kindThinking: "", keyThinkingSignature: ""}, event)
		q.emitLocked("thinking_start", q.addBlockLocked(block), nil)
	case kindToolUse:
		piName, ok := q.piToolNameLocked(q.turnStreamMessageID, cb)
		if !ok {
			b.debugf(
				"processStreamEvent: skipping tool_use for %s [%s], not shown to pi: CC rejects it and retries, or runs it "+
					"itself (a web call after a pi tool call)",
				str(cb[keyName]),
				str(cb["id"]),
			)

			return
		}

		q.turnToolCallIDs = append(q.turnToolCallIDs, str(cb["id"]))

		input := obj(cb[keyInput])
		if input == nil {
			input = map[string]any{}
		}

		q.emitLocked("toolcall_start", q.addBlockLocked(withIndex(map[string]any{
			keyType: kindToolCall, "id": cb["id"], keyName: piName, keyArguments: input, "partialJson": "",
		}, event)), nil)
	default:
		b.debugf("processStreamEvent: unhandled content_block_start type %v", cb[keyType])
	}
}

// streamBlockDeltaLocked appends a delta to the block it names. The caller holds q.mu.
func (b *Bridge) streamBlockDeltaLocked(q *QueryContext, event map[string]any) {
	index, block := q.findBlockLocked(event["index"])
	if block == nil {
		return
	}

	delta := obj(event[keyDelta])
	switch dt := str(delta[keyType]); {
	case dt == "text_delta" && block[keyType] == kindText:
		block[kindText] = str(block[kindText]) + str(delta[kindText])
		q.emitLocked("text_delta", index, map[string]any{keyDelta: str(delta[kindText])})
	case dt == "thinking_delta" && block[keyType] == kindThinking:
		block[kindThinking] = str(block[kindThinking]) + str(delta[kindThinking])
		q.emitLocked("thinking_delta", index, map[string]any{keyDelta: str(delta[kindThinking])})
	case dt == "input_json_delta" && block[keyType] == kindToolCall:
		block["partialJson"] = str(block["partialJson"]) + str(delta["partial_json"])
		if args := parsePartialJSON(str(block["partialJson"])); args != nil {
			block[keyArguments] = args
		}

		q.emitLocked("toolcall_delta", index, map[string]any{keyDelta: str(delta["partial_json"])})
	case dt == "signature_delta" && block[keyType] == kindThinking:
		block[keyThinkingSignature] = str(block[keyThinkingSignature]) + str(delta["signature"])
	default:
		b.debugf("processStreamEvent: unhandled content_block_delta type %v", delta[keyType])
	}
}

// streamBlockStopLocked closes the block it names. The caller holds q.mu.
func (b *Bridge) streamBlockStopLocked(q *QueryContext, event map[string]any) {
	index, block := q.findBlockLocked(event["index"])
	if block == nil {
		return
	}

	delete(block, "index")

	switch block[keyType] {
	case kindText:
		q.emitLocked("text_end", index, map[string]any{keyContent: block[kindText]})
	case kindThinking:
		q.emitLocked("thinking_end", index, map[string]any{keyContent: block[kindThinking]})
	case kindToolCall:
		q.turnSawToolCall = true
		b.settleToolCallArgsLocked(q, block)
		delete(block, "partialJson")
		q.emitLocked("toolcall_end", index, map[string]any{kindToolCall: deepCopy(block)})
	default:
		// Other block kinds are never opened, so there is nothing to close.
	}
}

// settleToolCallArgsLocked sets a closed tool call's arguments. CC's finished tool_use (already tapped into
// assistantSteps) carries the input it runs and records, e.g. "5" converted for an integer param (pi-claude-bridge
// #242). Copied, so pi can change its arguments without changing the recorded step.
func (b *Bridge) settleToolCallArgsLocked(q *QueryContext, block map[string]any) {
	if finished := q.finishedToolArgsLocked(str(block["id"])); finished != nil {
		block[keyArguments] = finished

		return
	}

	b.debugf(
		"WARNING: Claude Code's finished tool_use %s did not arrive before content_block_stop; keeping the streamed "+
			"arguments",
		str(block["id"]),
	)

	args := parsePartialJSON(str(block["partialJson"]))
	if args == nil {
		args = obj(block[keyArguments])
	}

	block[keyArguments] = mapToolArgs(str(block[keyName]), args)
}

// withIndex records Claude Code's block index; its absence from the block later marks a block that closed. An absent
// index stays absent.
func withIndex(block, event map[string]any) map[string]any {
	if idx := event["index"]; idx != nil {
		block["index"] = idx
	}

	return block
}

// findBlockLocked finds the block carrying Claude Code's index (nil matches nil, as undefined === undefined does).
func (q *QueryContext) findBlockLocked(index any) (int, map[string]any) {
	for i, raw := range q.blocksLocked() {
		if m := obj(raw); m != nil && m["index"] == index {
			return i, m
		}
	}

	return -1, nil
}

// dropUnfinishedStreamBlocksLocked removes the blocks of the message that just stopped which never got their
// content_block_stop, because the stream was cut inside them: a tool call carrying whatever JSON survived, under an id
// Claude Code drops and never dispatches, or a thinking block with no signature. Per block, not per message: blocks
// that did complete stay, tool calls included. Nothing here ends the pi turn; with no finished tool call left the
// resume is more of this turn.
func (b *Bridge) dropUnfinishedStreamBlocksLocked(q *QueryContext, why string) {
	blocks := q.blocksLocked()

	var dropped []string

	kept := append([]any{}, blocks[:min(q.turnStreamBlockStart, len(blocks))]...)
	for i := len(kept); i < len(blocks); i++ {
		m := obj(blocks[i])
		// index is deleted at content_block_stop, so it marks a block that never closed.
		if _, open := m["index"]; !open {
			kept = append(kept, blocks[i])

			continue
		}

		name := str(m[keyType])
		if id := str(m["id"]); id != "" {
			name += "[" + id + "]"
		}

		dropped = append(dropped, name)
	}

	if len(dropped) == 0 {
		return
	}

	q.turnOutput[keyContent] = kept

	b.debugf("dropUnfinishedStreamBlocks: %s; dropped %s", why, strings.Join(dropped, ","))

	q.turnToolCallIDs = q.toolCallIDsLocked()
	q.turnSawToolCall = q.sawToolCallLocked()
}

// dropAbandonedStreamBlocksLocked removes the blocks a stream Claude Code abandoned mid-message: a thinking block with
// no signature and a tool call CC will never dispatch would otherwise hang the turn or replay a broken block.
func (b *Bridge) dropAbandonedStreamBlocksLocked(q *QueryContext, why string) {
	blocks := q.blocksLocked()
	start := min(q.turnStreamBlockStart, len(blocks))

	types := make([]string, 0, len(blocks)-start)
	for _, raw := range blocks[start:] {
		types = append(types, str(obj(raw)[keyType]))
	}

	b.debugf(
		"dropAbandonedStreamBlocks: %s; dropped %d blocks from %s types=%s",
		why,
		len(types),
		q.turnStreamMessageID,
		strings.Join(types, ","),
	)

	q.turnOutput[keyContent] = append([]any{}, blocks[:start]...)
	q.turnAssistantIDs = slices.DeleteFunc(q.turnAssistantIDs, func(id string) bool { return id == q.turnStreamMessageID })
	q.turnToolCallIDs = []string{}
	q.turnSawToolCall = q.sawToolCallLocked()
	q.turnStreamOpen = false
}

// processAssistantMessage maps a complete assistant frame. It is the content path when no stream events preceded it
// (first message after a tool result) and when a stalled stream is retried without streaming, which arrives as one
// message under a new id. It keeps the stream lifecycle of processStreamEvent, ending on tool_use.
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
