package bridge

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/convert"
)

// deliverToolResults releases this turn's tool results to their MCP handlers, after first pushing any steer to Claude
// Code.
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

// claimResultsLocked pairs each result with its parked handler, or queues it for a handler that has not arrived.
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

// pushSteer writes a steer to Claude Code's stdin and waits for the write.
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
		// The query is ending: further input would wedge tool-result delivery.
		q.mu.Lock()
		q.removePendingSteer(uuid)
		q.mu.Unlock()
		b.debugf("provider: steer push rejected, delivering tool result anyway: %v", err)

		return
	}

	b.debugf("provider: steer written to CC stdin before tool result: %s", truncateRunes(text, steerLogRunes))
}

// piToolNameFor maps a Claude Code tool name to pi's, trying the lower-cased name second.
func piToolNameFor(name string, customToolNameToPi map[string]string) (string, bool) {
	if pi, ok := customToolNameToPi[name]; ok {
		return pi, true
	}

	pi, ok := customToolNameToPi[strings.ToLower(name)]

	return pi, ok
}

// sdkKeyRenames returns the Claude Code parameter names that differ from pi's native ones, by lower-case tool name.
func sdkKeyRenames(toolName string) map[string]string {
	switch toolName {
	case "read", "write":
		return map[string]string{keyFilePath: keyPath}
	case "edit":
		return map[string]string{
			keyFilePath: keyPath, "old_string": "oldText", "new_string": "newText", "old_text": "oldText",
			"new_text": "newText",
		}
	default:
		return nil
	}
}

// mapToolArgs renames SDK tool args to pi's.
func mapToolArgs(toolName string, args map[string]any) map[string]any {
	renames := sdkKeyRenames(strings.ToLower(toolName))
	result := make(map[string]any, len(args))
	// Originals first, so a native key beats an alias that renames onto it.
	for key, value := range args {
		if _, aliased := renames[key]; !aliased {
			result[key] = value
		}
	}

	for _, key := range sortedKeys(args) {
		if piKey, aliased := renames[key]; aliased {
			if _, taken := result[piKey]; !taken {
				result[piKey] = args[key]
			}
		}
	}
	// Pi bash has no default timeout; add a safety default.
	if strings.ToLower(toolName) == "bash" && result["timeout"] == nil {
		result["timeout"] = 120
	}

	return result
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	return keys
}
