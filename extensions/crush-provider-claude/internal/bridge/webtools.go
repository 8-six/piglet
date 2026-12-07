package bridge

// provider.webTools: Claude Code's own WebSearch and WebFetch, shown to pi as calls of web_search and web_fetch. Claude
// Code runs the call itself; pi "runs" its tool, whose only work is to wait here for Claude Code's answer
// (AwaitWebTool). So pi renders and records an ordinary tool call and result, and a session rebuilt from pi's history
// carries them.
//
// Two things differ from a pi tool served over MCP, where Claude Code parks on the handler until pi answers:
//   - Claude Code does not wait for pi. Once it has its answer it starts the next
//     API message while pi is still handing the result back, so the frame loop
//     holds that message until pi's next request attaches a stream (holdForPi).
//   - Claude Code runs a message's tools in order and parks on an MCP call before
//     starting a web call that follows it. pi answers only once all of its tools
//     are done, so a web call it waited on there would never return: such a call
//     stays inside Claude Code, unseen by pi (piToolNameLocked).

import (
	"context"
	"errors"
	"strings"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/convert"
)

// WebToolResult is Claude Code's answer to a web tool call.
type WebToolResult struct {
	Text    string
	IsError bool
}

// ErrNoWebCall is AwaitWebTool's answer for a call no live query made: another provider's model called the tool, or the
// query that made it has ended.
var ErrNoWebCall = errors.New("no Claude Code query is running this web tool call")

// webCall is one web tool call pi was handed. done closes once result is set.
type webCall struct {
	q      *QueryContext
	done   chan struct{}
	result WebToolResult
	// ended is set when the query went away before Claude Code answered. The call stays registered until pi's tool
	// collects the reason, which can be after the query ended.
	ended bool
}

// isWebToolLocked reports whether name is a Claude Code web tool of this query: the only names mapped to pi without the
// MCP prefix. The caller holds q.mu.
func (q *QueryContext) isWebToolLocked(name string) bool {
	_, ok := q.customToolNameToPi[name]

	return ok && !strings.HasPrefix(strings.ToLower(name), convert.MCPToolPrefix)
}

// isPiWebToolLocked reports whether name is the pi tool standing for a Claude Code web tool of this query. The caller
// holds q.mu.
func (q *QueryContext) isPiWebToolLocked(name string) bool {
	for sdkName, pi := range q.customToolNameToPi {
		if pi == name && q.isWebToolLocked(sdkName) {
			return true
		}
	}

	return false
}

// piToolNameLocked is the pi tool a tool_use block of API message msgID is shown to pi as; ok is false for a block pi
// must not see. The stream, the assistant-message fallback and the recording tap all ask it, in block order, so they
// agree: a web call is hidden when a pi tool call precedes it in its message (see the file comment), and the first
// answer for a call stands. The caller holds q.mu.
func (q *QueryContext) piToolNameLocked(msgID string, block map[string]any) (string, bool) {
	name := str(block[keyName])

	pi, ok := piToolNameFor(name, q.customToolNameToPi)
	if !ok {
		return "", false
	}

	if !q.isWebToolLocked(name) {
		q.piToolInMessage[msgID] = true

		return pi, true
	}

	id := str(block["id"])

	hidden, decided := q.hiddenWebCalls[id]
	if !decided {
		hidden = q.piToolInMessage[msgID]
		q.hiddenWebCalls[id] = hidden
	}

	return pi, !hidden
}

// expectWebCallsLocked registers the web calls of the message pi is about to be handed, so the pi tool finds them. The
// caller holds q.mu.
func (b *Bridge) expectWebCallsLocked(q *QueryContext) {
	b.webMu.Lock()
	defer b.webMu.Unlock()

	for _, raw := range q.blocksLocked() {
		block := obj(raw)

		id := str(block["id"])
		if block[keyType] != kindToolCall || id == "" || !q.isPiWebToolLocked(str(block[keyName])) {
			continue
		}

		if _, known := b.webCalls[id]; !known {
			b.webCalls[id] = &webCall{q: q, done: make(chan struct{})}
		}
	}
}

// answerWebCalls hands the tool results of a user frame to the web calls waiting on them.
func (b *Bridge) answerWebCalls(frame map[string]any) {
	for _, raw := range list(obj(frame[keyMessage])[keyContent]) {
		block := obj(raw)
		if block[keyType] != "tool_result" {
			continue
		}

		b.webMu.Lock()

		call := b.webCalls[str(block["tool_use_id"])]
		if call != nil && !call.answered() {
			call.result = WebToolResult{Text: toolResultText(block[keyContent]), IsError: typed[bool](block["is_error"])}
			close(call.done)
			b.debugf("web tool: Claude Code answered [%s]", str(block["tool_use_id"]))
		}
		b.webMu.Unlock()
	}
}

func (c *webCall) answered() bool {
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}

// toolResultText flattens a tool_result's content (a string, or text blocks) to text.
func toolResultText(content any) string {
	if s, ok := content.(string); ok {
		return s
	}

	var parts []string

	for _, raw := range list(content) {
		if block := obj(raw); block[keyType] == kindText {
			parts = append(parts, str(block[kindText]))
		}
	}

	return strings.Join(parts, "\n")
}

// webCallCounts are q's web calls pi has not handed back yet, and how many of them Claude Code has not answered.
func (b *Bridge) webCallCounts(q *QueryContext) (unanswered, total int) {
	b.webMu.Lock()
	defer b.webMu.Unlock()

	for _, call := range b.webCalls {
		if call.q != q {
			continue
		}

		total++

		if !call.answered() {
			unanswered++
		}
	}

	return unanswered, total
}

// takeWebResults drops from results the ones pi hands back for q's web calls: Claude Code produced them itself, so no
// MCP handler waits for them.
func (b *Bridge) takeWebResults(q *QueryContext, results []convert.McpResult) []convert.McpResult {
	b.webMu.Lock()
	defer b.webMu.Unlock()

	kept := make([]convert.McpResult, 0, len(results))
	for _, r := range results {
		if call := b.webCalls[r.ToolCallID]; call != nil && call.q == q {
			delete(b.webCalls, r.ToolCallID)

			continue
		}

		kept = append(kept, r)
	}

	return kept
}

// endWebCalls settles q's web calls when its Claude Code process is going away: a pi tool still waiting is answered
// with reason, and nothing of q stays behind.
func (b *Bridge) endWebCalls(q *QueryContext, reason string) {
	b.webMu.Lock()
	defer b.webMu.Unlock()

	for id, call := range b.webCalls {
		if call.q != q {
			continue
		}

		if !call.answered() {
			call.result = WebToolResult{Text: reason, IsError: true}
			call.ended = true
			close(call.done)

			continue
		}

		delete(b.webCalls, id)
	}
}

// AwaitWebTool is the pi side of a web tool call: it returns what Claude Code answered the call toolCallID with,
// waiting for it if need be. ErrNoWebCall means no query made that call. ctx ending is pi giving up on the tool (an
// abort): the query that made the call is aborted too, or Claude Code would write the rest of the turn for nobody.
func (b *Bridge) AwaitWebTool(ctx context.Context, toolCallID string) (WebToolResult, error) {
	b.webMu.Lock()
	call := b.webCalls[toolCallID]
	b.webMu.Unlock()

	if call == nil {
		return WebToolResult{}, ErrNoWebCall
	}

	select {
	case <-call.done:
		b.webMu.Lock()
		if call.ended {
			delete(b.webCalls, toolCallID)
		}
		b.webMu.Unlock()

		return call.result, nil
	case <-ctx.Done():
		call.q.mu.Lock()
		abort := call.q.abort
		call.q.mu.Unlock()

		if abort != nil {
			b.debugf("web tool: pi gave up on [%s], aborting its query", toolCallID)
			abort()
		}

		return WebToolResult{}, ctx.Err()
	}
}

// piHoldChannel returns the channel released when pi's next request attaches a stream, and whether the frame loop must
// wait on it: pi has no stream yet, the query lives, and every web call is answered.
func (b *Bridge) piHoldChannel(q *QueryContext) (hold chan struct{}, waiting bool) {
	q.mu.Lock()

	waiting = q.currentPiStream == nil && !q.abandoned
	if waiting && q.hold == nil {
		q.hold = make(chan struct{})
	}

	hold = q.hold
	q.mu.Unlock()

	if !waiting {
		return nil, false
	}

	if unanswered, total := b.webCallCounts(q); total == 0 || unanswered > 0 {
		return nil, false
	}

	return hold, true
}

// holdsFrame reports whether frame is new content that must wait for pi: not a nested frame and not a late echo of a
// message pi already has.
func holdsFrame(q *QueryContext, frame map[string]any) bool {
	switch str(frame[keyType]) {
	case kindResult:
		return true
	case kindStreamEvent:
		return topLevel(frame)
	case kindAssistant:
		q.mu.Lock()
		step := q.assistantSteps[str(obj(frame[keyMessage])["id"])]
		late := step != nil && step.emitted != nil
		q.mu.Unlock()

		return topLevel(frame) && !late
	default:
		return false
	}
}

// holdForPi keeps the frame loop from reading past the point pi has caught up with. After a turn ended on a web call,
// Claude Code goes on to its next API message as soon as it has the result, while pi is still returning that result:
// with no stream attached the message would have nowhere to go. frame waits here until pi's next request attaches a
// stream (releaseHold), the query is replaced, or ctx ends. Frames that are not new content pass: the tool results that
// answer pi's tools, late echoes of the message pi already has, and everything while a web call is still unanswered (a
// result frame then means the call never will be). Claude Code is not blocked meanwhile: the client queues what it
// sends.
func (b *Bridge) holdForPi(ctx context.Context, q *QueryContext, frame map[string]any) {
	if !holdsFrame(q, frame) {
		return
	}

	held := false

	for ctx.Err() == nil {
		hold, waiting := b.piHoldChannel(q)
		if !waiting {
			break
		}

		if !held {
			held = true

			b.debugf("web tool: holding Claude Code's next %s until pi returns the web tool result", str(frame[keyType]))
		}

		select {
		case <-hold:
		case <-ctx.Done():
		}
	}

	if held {
		b.debugf("web tool: released, aborted=%t", ctx.Err() != nil)
	}
}

// releaseHoldLocked wakes a frame loop waiting in holdForPi. The caller holds q.mu.
func (q *QueryContext) releaseHoldLocked() {
	if q.hold != nil {
		close(q.hold)
		q.hold = nil
	}
}

// HasWebCall reports whether a live query handed pi the web call toolCallID, so its result will come from Claude Code.
func (b *Bridge) HasWebCall(toolCallID string) bool {
	b.webMu.Lock()
	defer b.webMu.Unlock()

	_, ok := b.webCalls[toolCallID]

	return ok
}
