package bridge

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
)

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

// endStreamLocked pushes the terminal event and detaches the stream.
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
// the result on its next call.
func (b *Bridge) endOnToolUseLocked(q *QueryContext) {
	q.turnOutput["stopReason"] = kindToolUseCamel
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

// emitLocked pushes a content event.
func (q *QueryContext) emitLocked(typ string, index int, extra map[string]any) {
	if q.currentPiStream == nil {
		return
	}

	event := map[string]any{keyType: typ, "contentIndex": index}
	maps.Copy(event, extra)

	q.pushLocked(event)
}

// withIndex records Claude Code's block index; its absence from the block later marks a block that closed.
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
// Claude Code drops and never dispatches, or a thinking block with no signature.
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
