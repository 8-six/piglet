package bridge

import (
	"context"
	"fmt"
	"strings"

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

// deliverToolResults releases this turn's tool results to their MCP handlers, after first pushing any steer to Claude
// Code.
//
// The order is mandatory. The steer and the MCP tool result travel back over the same stdin FIFO; waiting for the push
// ack (the writer is done with the message) before resolving any handler guarantees Claude Code enqueues the steer
// before it reads the tool result, so its post-tool-call drain sees it this turn. Resolve first and the steer silently
// degrades to follow-up semantics. Both the drain and the FIFO ordering are Claude Code internals.
//
// Results pair with handlers by tool use id. host may be nil (no stuck-handler notice). history is pi's conversation
// without system messages; it registers the results and any steer with the recording.
func (b *Bridge) deliverToolResults(
	ctx context.Context, host Host, q *QueryContext, results []convert.McpResult, steer []any, history []map[string]any,
) {
	contextLength := len(history)

	err := q.recording.Results(history)
	if err != nil {
		b.debugf("recording: tool results could not be digested: %v", err)
	}

	if len(steer) > 0 {
		b.pushSteer(ctx, q, steer, history)
	}

	q.mu.Lock()
	releases, logs := q.claimResultsLocked(results, contextLength)
	waiting := len(q.pendingToolCalls)
	q.mu.Unlock()

	for _, l := range logs {
		b.debugf("%s", l)
	}

	for _, r := range releases {
		r.pending.Resolve(r.result)
	}

	if waiting > 0 {
		b.debugf("WARNING: %d MCP handlers still waiting after delivering %d results", waiting, len(results))

		if host != nil {
			host.Notify(
				fmt.Sprintf("Claude bridge: %d tool handler(s) still waiting — provider may be stuck", waiting), "warning",
			)
		}
	}
}

// resultRelease is a tool result paired with the handler parked for it.
type resultRelease struct {
	pending PendingToolCall
	result  convert.McpResult
}

// claimResultsLocked pairs each result with its parked handler, or queues it for a handler that has not arrived. It
// returns the pairs to release and the log lines to write once q.mu is free. The caller holds q.mu.
func (q *QueryContext) claimResultsLocked(
	results []convert.McpResult, contextLength int,
) (releases []resultRelease, logs []string) {
	logs = append(logs, fmt.Sprintf(
		"provider: tool results, %d results, %d waiting handlers, ctx.msgs=%d",
		len(results), len(q.pendingToolCalls), contextLength,
	))

	for _, result := range results {
		id := result.ToolCallID
		pending, parked := q.pendingToolCalls[id]

		switch {
		case parked && id != "":
			delete(q.pendingToolCalls, id)

			releases = append(releases, resultRelease{pending, result})

			errored := ""
			if result.IsError {
				errored = " (error)"
			}

			logs = append(logs, fmt.Sprintf(
				"provider: resolving %s [%s]%s %s", pending.ToolName, id, errored,
				truncateRunes(jsonForLog(result.Content), toolResultLogRunes),
			))
		case id != "":
			q.pendingResults[id] = result
			logs = append(logs, fmt.Sprintf("provider: queued result [%s] (%d pending)", id, len(q.pendingResults)))
		default:
			logs = append(logs, "WARNING: tool result without toolCallId, cannot match")
		}

		if len(q.pendingToolCalls) > 0 && len(q.pendingResults) > 0 {
			logs = append(logs, fmt.Sprintf(
				"BUG: both maps non-empty! handlers=%d results=%d", len(q.pendingToolCalls), len(q.pendingResults),
			))
		}
	}

	return releases, logs
}

// pushSteer writes a steer to Claude Code's stdin and waits for the write. A steer that cannot be written leaves a
// coverage gap (no replay acknowledgement ever comes, so the next sync imports it from pi); the tool results are
// delivered anyway.
func (b *Bridge) pushSteer(ctx context.Context, q *QueryContext, steer []any, history []map[string]any) {
	parts := make([]string, len(steer))
	for i, raw := range steer {
		if blk := obj(raw); blk[keyType] == kindText {
			parts[i] = str(blk[kindText])
		} else {
			parts[i] = "[image]"
		}
	}

	text := strings.Join(parts, "\n")

	q.mu.Lock()
	ps := q.promptStream

	uuid := ""
	if ps != nil {
		uuid = newUUID()
		// Registered before the write: a result can arrive during it.
		q.addPendingSteer(uuid)
	}
	q.mu.Unlock()

	if ps == nil {
		b.debugf("WARNING: steer with no prompt stream, dropping: %s", truncateRunes(text, steerLogRunes))

		return
	}

	err := q.recording.Users(history, turnStart(history), uuid, false, true)
	if err != nil {
		b.debugf("recording: steer could not be digested: %v", err)
	}

	msg := userMessage(steer, "next")

	msg.UUID = uuid

	err = ps.Push(ctx, msg)
	if err != nil {
		// The query is ending: further input would wedge tool-result delivery. No replay acknowledgement means no
		// coverage slot; the next sync imports the steer from pi.
		q.mu.Lock()
		q.removePendingSteer(uuid)
		q.mu.Unlock()
		b.debugf("provider: steer push rejected, delivering tool result anyway: %v", err)

		return
	}

	b.debugf("provider: steer written to CC stdin before tool result: %s", truncateRunes(text, steerLogRunes))
}
