package bridge

import (
	"context"
	"fmt"
	"runtime/debug"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/convert"
	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/trace"
)

// errorStream is a stream that fails its turn with message.
func errorStream(model map[string]any, message string) *sdk.ModelEventStream {
	stream := sdk.CreateAssistantMessageEventStream()
	stream.Push(
		map[string]any{keyType: kindError, keyReason: kindError, kindError: newAssistantOutput(model, "", kindError,
			message)},
	)

	return stream
}

// abortedStream is a stream that ends its turn as aborted.
func abortedStream(model map[string]any) *sdk.ModelEventStream {
	stream := sdk.CreateAssistantMessageEventStream()
	stream.Push(
		map[string]any{
			keyType: kindError, keyReason: stopAborted, kindError: newAssistantOutput(model, "", stopAborted,
				"Operation aborted"),
		},
	)

	return stream
}

// messagesOf is the context's messages, whichever slice type the host decoded them to.
func messagesOf(piContext map[string]any) []map[string]any {
	switch m := piContext["messages"].(type) {
	case []map[string]any:
		return m
	case []any:
		out := make([]map[string]any, 0, len(m))
		for _, raw := range m {
			if msg := obj(raw); msg != nil {
				out = append(out, msg)
			}
		}

		return out
	}

	return nil
}

// nonSystem is the conversation without pi's system messages.
func nonSystem(messages []map[string]any) []map[string]any {
	all := make([]any, len(messages))
	for i, m := range messages {
		all[i] = m
	}

	return convert.NonSystemMessages(all)
}

// streamCall is one provider call: its stream and the pi values it carries. The call's context travels as a parameter.
type streamCall struct {
	host        Host
	stream      *sdk.ModelEventStream
	model       map[string]any
	piContext   map[string]any
	messages    []map[string]any
	options     map[string]any
	piSessionID string
}

// lastRole is the role of the call's last message, "" for none.
func (c *streamCall) lastRole() string {
	if len(c.messages) == 0 {
		return ""
	}

	return str(c.messages[len(c.messages)-1]["role"])
}

// StreamSimple is the provider entry point.
func (b *Bridge) StreamSimple(
	ctx context.Context, host Host, model, piContext, options map[string]any,
) (stream *sdk.ModelEventStream, err error) {
	defer func() {
		if r := recover(); r != nil {
			b.debugf("provider: recovered from panic: %v\n%s", r, debug.Stack())
			stream, err = errorStream(model, fmt.Sprintf("claude bridge internal error: %v", r)), nil
		}
	}()

	return b.streamSimple(ctx, host, model, piContext, options), nil
}

//nolint:cyclop,funlen,gocognit,revive // port of the reference; its control flow and names stay comparable
func (b *Bridge) streamSimple(
	ctx context.Context, host Host, model, piContext, options map[string]any,
) *sdk.ModelEventStream {
	b.showStartupNoticeOnce(host)
	// PiG hands providers a transcript (prompt and tools folded into system
	// messages): fold it back out to the prompt and tools fields every sync and prompt-capture lookup below assumes.
	piContext = convert.ToBridgeContext(piContext)
	messages := messagesOf(piContext)

	// Compaction, branch-summary and bug-report calls use cacheRetention "none".
	if str(options["cacheRetention"]) == valueNone {
		b.debugf("provider: one-off summarizer call (cacheRetention none) routed to isolated summary, msgs=%d", len(messages))
		// IsolatedStream never errs: a failure is the stream's error event.
		isolated, _ := b.IsolatedStream(ctx, host, model, piContext, options, "compact-summary", nil, nil)

		return isolated
	}

	call := &streamCall{
		host: host, stream: sdk.CreateAssistantMessageEventStream(), model: model, piContext: piContext,
		messages: messages, options: options, piSessionID: str(options["sessionId"]),
	}
	if trace.Enabled() {
		trace.Event(
			keyInput,
			map[string]any{"piSession": call.piSessionID, keyModel: str(model["id"]), "messages": trace.Messages(messages)},
		)
	}

	activeQuery := b.hasActiveQuery()
	b.debugf("provider: streamSimple called, activeQuery=%t, lastMsgRole=%s", activeQuery, call.lastRole())

	parked := b.findParkedQuery(ctx, call)
	if parked.failure != nil {
		return parked.failure
	}

	if parked.rewritten {
		// Recomputed, not cleared: a reentrant subagent may still hold a query of its own.
		activeQuery = b.hasActiveQuery()
	}

	if activeQuery && call.lastRole() == kindUser && len(parked.results) == 0 {
		b.debugf("provider: active query user-only call treated as reentrant fresh query, ctx.msgs=%d", len(messages))
	}

	if parked.query != nil {
		return b.deliverToParked(ctx, call, parked)
	}

	// --- Orphaned tool result (e.g. the user aborted a tool call) --- The query is gone but pi still delivered the
	// result: end the turn so pi waits for the next real user message.
	unparkedToolResult := call.lastRole() == kindToolResult && !parked.rewritten
	if unparkedToolResult && ctx.Err() != nil {
		b.debugf("provider: orphaned tool result after abort, emitting end_turn")
		// No query owns this result, so there is no context to reset: a throwaway supplies the empty message this turn
		// ends with.
		c := newQueryContext()
		c.resetTurnState(model)
		call.stream.Push(map[string]any{keyType: eventDone, keyReason: stopStop, keyMessage: c.turnOutput})

		return call.stream
	}

	// A fresh request replaces a parked query of this same pi session.
	if call.piSessionID != "" {
		for _, other := range b.liveContexts() {
			if other.piSessionID == call.piSessionID {
				b.discardRewrittenQuery(ctx, other, discardedQueryReason)
			}
		}
	}

	return b.freshQuery(ctx, call, unparkedToolResult, parked.rewritten)
}
