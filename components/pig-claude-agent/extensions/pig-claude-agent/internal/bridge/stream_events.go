package bridge

import (
	"encoding/json"
	"fmt"
	"slices"
)

// processStreamEvent maps one stream_event frame to pi events.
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

// streamMessageStopLocked closes a message, ending the pi stream when it held a completed tool call.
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
	// Still open from an earlier message_start: Claude Code gave up on that stream and is retrying it.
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
		piName, ok := piToolNameFor(str(cb[keyName]), q.customToolNameToPi)
		if !ok {
			b.debugf(
				"processStreamEvent: skipping tool_use for %s [%s], not shown to pi: CC rejects it and retries",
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

// settleToolCallArgsLocked sets a closed tool call's arguments.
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

// deepCopy copies the JSON-shaped values assistant messages are made of.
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
//
//nolint:ireturn // a generic cast returns its type parameter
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
