package bridge

import (
	"slices"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/convert"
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
// parked, queued or emitted. nil when none matches. Tool-call ids repeat across sessions whenever one copies another's
// history (a fork, a worker seeded from its host), so an id alone could deliver one session's turn into another's
// Claude Code query (pi-claude-bridge #111).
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
