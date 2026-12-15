package bridge

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/ccproto"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/convert"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/mcptools"
)

// recorder logs the interleaving of stdin writes, acks and handler releases.
type recorder struct {
	mu    sync.Mutex
	items []string
}

func (r *recorder) add(s string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.items = append(r.items, s)
}

func (r *recorder) list() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]string(nil), r.items...)
}

// consumeHarness is a live query: a QueryContext with an open pi stream, a fake client and the real MCP server for its
// tools.
type consumeHarness struct {
	b       *Bridge
	host    *recordingHost
	agent   string
	q       *QueryContext
	stream  *sdk.ModelEventStream
	client  *fakeClient
	server  *mcptools.Server
	ctx     context.Context
	cancelQ context.CancelFunc
	started []<-chan struct{}
}

func newConsumeHarness(t *testing.T, tools ...string) *consumeHarness {
	t.Helper()
	b, _, agent := newTestBridge(t, true)
	h := &consumeHarness{b: b, host: &recordingHost{}, agent: agent, client: newFakeClient()}
	h.q, h.stream = newStreamContext(tools...)
	h.q.activeQuery = h.client
	b.registerContext(h.q)
	h.ctx, h.cancelQ = context.WithCancel(context.Background())

	t.Cleanup(func() {
		h.cancelQ()

		_ = h.client.Close(context.Background())
		for _, done := range h.started { // the log directory is removed after this
			<-done
		}
	})

	if len(tools) > 0 {
		defs := make([]map[string]any, 0, len(tools))
		for _, n := range tools {
			defs = append(
				defs,
				map[string]any{
					"name": n, "description": n, "parameters": map[string]any{"type": "object", "properties": map[string]any{}},
				},
			)
		}

		server, err := b.buildMcpServer(defs, h.q)
		if err != nil {
			t.Fatal(err)
		}

		h.server = server
	}

	return h
}

// start runs the query on its own goroutine, as the provider does.
func (h *consumeHarness) start() <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)

		h.b.runConsume(h.ctx, h.host, h.q, h.client, nil)
	}()

	h.started = append(h.started, done)

	return done
}

// call sends a tools/call; a call still parked when the test ends is cancelled.
func (h *consumeHarness) call(t *testing.T, name, id string) <-chan toolReply {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	return callTool(ctx, h.server, name, id)
}

func parkedIDs(q *QueryContext) []string {
	q.mu.Lock()
	defer q.mu.Unlock()

	ids := make([]string, 0, len(q.pendingToolCalls))
	for id := range q.pendingToolCalls {
		ids = append(ids, id)
	}

	return ids
}

func queuedIDs(q *QueryContext) []string {
	q.mu.Lock()
	defer q.mu.Unlock()

	ids := make([]string, 0, len(q.pendingResults))
	for id := range q.pendingResults {
		ids = append(ids, id)
	}

	return ids
}

func waitParked(t *testing.T, q *QueryContext, n int) {
	t.Helper()
	waitFor(t, "parked handlers", func() bool { return len(parkedIDs(q)) == n })
}

func mcpResult(id, text string, isError bool) convert.McpResult {
	return convert.McpResult{ToolCallID: id, Content: convert.McpContent{{"type": "text", "text": text}}, IsError: isError}
}

func terminalEvents(events []map[string]any) []map[string]any {
	var out []map[string]any

	for _, e := range events {
		if e["type"] == "done" || e["type"] == "error" {
			out = append(out, e)
		}
	}

	return out
}

// --- frames ---

// cev is a main-conversation stream_event frame, as Claude Code sends it (parent_tool_use_id null).
func cev(event string) string {
	return `{"type":"stream_event","parent_tool_use_id":null,"event":` + event + `}`
}

func toolUseFrames(id string) []any {
	return []any{
		cev(`{"type":"message_start","message":{"id":"msg_` + id + `","usage":{}}}`),
		cev(
			`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","id":"` + id + `","name":"mc` +
				`p__custom-tools__read","input":{}}}`,
		),
		cev(`{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta","partial_json":"{\"path\":\"a\"}"}}`),
		// Claude Code echoes the completed block, with the input it will run, before closing it.
		assistantEcho(
			"msg_"+id,
			map[string]any{
				"type": "tool_use", "id": id, "name": "mcp__custom-tools__read", "input": map[string]any{"path": "a"},
			},
		),
		cev(`{"type":"content_block_stop","index":0}`),
		cev(`{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{}}`),
		cev(`{"type":"message_stop"}`),
	}
}

func textStartFrames() []any {
	return []any{
		cev(`{"type":"message_start","message":{"id":"msg_text","usage":{}}}`),
		cev(`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`),
		cev(`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"partial"}}`),
	}
}

func successFrame() map[string]any {
	return map[string]any{"type": "result", "subtype": "success", "is_error": false, "result": "DONE"}
}

const overloaded = "API Error: Overloaded"

func errorResultFrame() map[string]any {
	return map[string]any{"type": "result", "subtype": "success", "is_error": true, "result": overloaded}
}

// replayOf is the replay acknowledgement Claude Code sends for a message we wrote.
func replayOf(t *testing.T, msg ccproto.UserMessage, extra map[string]any) map[string]any {
	t.Helper()

	raw, err := json.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}

	var m map[string]any

	err = json.Unmarshal(raw, &m)
	if err != nil {
		t.Fatal(err)
	}

	m["isReplay"] = true
	maps.Copy(m, extra)

	return m
}

func wireOf(t *testing.T, msg ccproto.UserMessage) map[string]any {
	t.Helper()
	m := replayOf(t, msg, nil)
	delete(m, "isReplay")

	return m
}

// consumeFrames runs consumeQuery over a scripted client that exits cleanly after frames.
func (h *consumeHarness) consumeFrames(frames ...any) consumeResult {
	fc := newFakeClient()
	defer func() { _ = fc.Close(context.Background()) }()

	fc.emit(frames...)
	fc.exit(0, "")

	return h.b.consumeQuery(h.ctx, h.host, h.q, fc)
}

var uuidPattern = regexp.MustCompile(`^[0-9a-f-]{36}$`)

// --- unit-queue.mjs ---

// steerHarness is a query whose input goes through the real writer goroutine.
type steerHarness struct {
	*consumeHarness

	writer   *fakeClient
	pumpDone chan struct{}
}

func newSteerHarness(t *testing.T) *steerHarness {
	t.Helper()

	h := &steerHarness{consumeHarness: newConsumeHarness(t), writer: newFakeClient(), pumpDone: make(chan struct{})}

	h.q.promptStream = newPromptStream()
	go func() {
		defer close(h.pumpDone)

		h.b.pumpPrompt(h.ctx, h.writer, h.q.promptStream)
	}()

	t.Cleanup(func() { h.cancelQ(); <-h.pumpDone; _ = h.writer.Close(context.Background()) })

	return h
}

func (h *steerHarness) steer(_ int) {
	h.b.deliverToolResults(
		h.ctx, h.host, h.q, nil, []any{map[string]any{"type": "text", "text": "Continue with the next tool."}}, nil,
	)
}

func (h *steerHarness) assertClosed(t *testing.T) {
	t.Helper()
	receive(t, h.pumpDone, "the writer to finish")

	err := h.q.promptStream.Push(context.Background(), userMessage("too late", ""))
	if err == nil || !strings.Contains(err.Error(), "closed") {
		t.Fatalf("push after close = %v", err)
	}
}

func TestQueuedSteer(t *testing.T) {
	t.Run("keeps input open until every queued steer is replayed and its turn completes", func(t *testing.T) {
		h := newSteerHarness(t)
		h.steer(1)

		first := h.writer.writes()[0]
		if !uuidPattern.MatchString(first.UUID) {
			t.Fatalf("uuid = %q", first.UUID)
		}

		h.consumeFrames(successFrame(), wireOf(t, first), successFrame(),
			replayOf(t, first, map[string]any{"parent_tool_use_id": "subagent"}), successFrame())

		h.steer(2)

		sent := h.writer.writes()
		if sent[0].UUID == sent[1].UUID {
			t.Fatalf("uuids=%q/%q", sent[0].UUID, sent[1].UUID)
		}

		h.consumeFrames(replayOf(t, first, nil), successFrame())

		err := h.q.promptStream.Push(context.Background(), userMessage("input still connected", ""))
		if err != nil {
			t.Fatalf("input closed early: %v", err)
		}

		h.consumeFrames(replayOf(t, sent[1], nil), successFrame())
		h.assertClosed(t)
	})

	t.Run("keeps input open during user replay and closes at the following result", func(t *testing.T) {
		h := newSteerHarness(t)
		h.steer(1)
		h.consumeFrames(replayOf(t, h.writer.writes()[0], nil))

		err := h.q.promptStream.Push(context.Background(), userMessage("input stays open until the result", ""))
		if err != nil {
			t.Fatalf("input closed early: %v", err)
		}

		h.consumeFrames(successFrame())
		h.assertClosed(t)
	})

	t.Run("protects a steer before its input write is acknowledged", func(t *testing.T) {
		h := newSteerHarness(t)
		gate := make(chan struct{})

		var once sync.Once

		h.writer.onWrite = func(ccproto.UserMessage) error {
			once.Do(func() { <-gate })

			return nil
		}

		delivery := make(chan struct{})
		go func() { defer close(delivery); h.steer(1) }()

		waitFor(t, "the steer write", func() bool { return len(h.writer.writes()) == 1 })

		message := h.writer.writes()[0]
		h.consumeFrames(successFrame()) // the steer is not acknowledged yet: input must stay open
		close(gate)                     // acknowledges the write
		receive(t, delivery, "delivery")

		err := h.q.promptStream.Push(context.Background(), userMessage("still connected", ""))
		if err != nil {
			t.Fatalf("input closed early: %v", err)
		}

		h.consumeFrames(replayOf(t, message, nil), successFrame())
		receive(t, h.pumpDone, "the writer to finish")

		if _, _, ends := h.writer.counts(); ends != 1 {
			t.Fatalf("EndInput calls = %d", ends)
		}
	})

	t.Run("does not wait for a failed steer write at completion", func(t *testing.T) {
		h := newSteerHarness(t)
		//nolint:err113 // test double; the text is the point
		h.writer.onWrite = func(ccproto.UserMessage) error { return errors.New("write failed") }
		h.steer(1)
		h.consumeFrames(successFrame())
		receive(t, h.pumpDone, "the writer to finish")

		if len(h.q.pendingSteerUUIDs) != 0 {
			t.Fatalf("a rejected steer must not keep stdin open: uuids=%v", h.q.pendingSteerUUIDs)
		}

		err := h.q.promptStream.Push(context.Background(), userMessage("too late", ""))
		if err == nil {
			t.Fatal("push accepted after the failed write")
		}
	})

	for _, c := range []struct {
		name   string
		result map[string]any
		steer  bool
	}{
		{"ordinary completion", successFrame(), false},
		{"success failure", errorResultFrame(), true},
		{"error_during_execution failure", map[string]any{
			"type": "result", "subtype": "error_during_execution", "errors": []any{"failed"},
		}, true},
	} {
		t.Run("closes on "+c.name+" without steer replays", func(t *testing.T) {
			h := newSteerHarness(t)
			if c.steer {
				h.steer(1)
			}

			h.consumeFrames(c.result)
			h.assertClosed(t)
		})
	}

	// Claude Code still runs a queued steer after an error result, even with stdin closed. Its turn must not reach pi,
	// where its stop reason replaced the failure.
	t.Run("ends the query at an error result even with a steer queued", func(t *testing.T) {
		h := newSteerHarness(t)
		h.steer(1)
		later := []any{
			replayOf(t, h.writer.writes()[0], nil),
			cev(`{"type":"message_start","message":{"id":"msg_steer","usage":{}}}`),
			cev(`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{}}`),
			successFrame(),
		}

		fc := newFakeClient()
		defer func() { _ = fc.Close(context.Background()) }()

		fc.emit(errorResultFrame())
		fc.emit(later...)
		res := h.b.consumeQuery(h.ctx, h.host, h.q, fc)

		if res.Failure == nil || res.Failure.Error() != overloaded {
			t.Fatalf("failure = %v", res.Failure)
		}

		waitFor(t, "the script to move on", func() bool { return fc.attempts.Load() >= 2 })

		if fc.sent.Load() != 1 {
			t.Fatalf("frames pulled = %d, want 1", fc.sent.Load())
		}

		if h.q.turnOutput["stopReason"] != "error" || h.q.turnOutput["errorMessage"] != overloaded {
			t.Fatalf("turn = %v", h.q.turnOutput)
		}

		h.assertClosed(t)
	})
}

// --- unit-discard-rewritten-query.mjs ---

type parked struct {
	q      *QueryContext
	client *fakeClient
	events *recorder
	ps     *PromptStream
}

// parkedQuery is a query parked mid-turn: CC asked for a tool and waits for the answer.
func parkedQuery(t *testing.T, b *Bridge, toolCallID, piSessionID string) *parked {
	t.Helper()

	p := &parked{q: newQueryContext(), client: newFakeClient(), events: &recorder{}, ps: newPromptStream()}

	t.Cleanup(func() { _ = p.client.Close(context.Background()) })

	p.client.onInterrupt = func() { p.events.add("interrupt") }
	p.client.onClose = func() { p.events.add("close") }
	p.q.activeQuery = p.client
	p.q.piSessionID = piSessionID
	p.q.turnToolCallIDs = []string{toolCallID}
	p.q.pendingToolCalls[toolCallID] = PendingToolCall{ToolName: "read", Resolve: func(r convert.McpResult) {
		text := r.Content[0]["text"].(string)
		p.events.add("release:" + text[:min(20, len(text))])
	}}
	p.q.promptStream = p.ps
	b.registerContext(p.q)

	return p
}

// Provider env from pi (a credential's env or the caller's) reaches the child, except the variables the bridge reads
// Claude Code's session files through.
func TestProviderEnv(t *testing.T) {
	env, err := providerEnv(map[string]any{"env": map[string]any{"ANTHROPIC_BASE_URL": "", "HTTPS_PROXY": "http://p"}})
	if err != nil || !reflect.DeepEqual(env, []string{"ANTHROPIC_BASE_URL=", "HTTPS_PROXY=http://p"}) {
		t.Fatalf("env = %q, %v", env, err)
	}

	env, err = providerEnv(map[string]any{})
	if err != nil || env != nil {
		t.Fatalf("no env: %q, %v", env, err)
	}

	_, err = providerEnv(map[string]any{"env": map[string]any{"claude_config_dir": "/elsewhere", "HOME": "/h"}})
	if err == nil || !strings.Contains(err.Error(), "can't set HOME, claude_config_dir") {
		t.Fatalf("err = %v", err)
	}
}

func TestToolUseForAToolWeDoNotServe(t *testing.T) {
	toolMap := map[string]string{"mcp__custom-tools__bash": "bash"}
	turn := func(name, id string) []any {
		return []any{
			cev(
				`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","name":"` + name + `","i` +
					`d":"` + id + `","input":{}}}`,
			),
			cev(
				`{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta",` +
					`"partial_json":"{\"command\":\"ls\"}"}}`,
			),
			cev(`{"type":"content_block_stop","index":0}`),
			cev(`{"type":"message_stop"}`),
		}
	}
	newCtx := func(t *testing.T) *consumeHarness {
		t.Helper()

		h := newConsumeHarness(t)
		h.q.customToolNameToPi = toolMap

		return h
	}
	toolCalls := func(q *QueryContext) [][2]string {
		blocks := blocksOfType(q, "toolCall")

		out := make([][2]string, 0, len(blocks))
		for _, blk := range blocks {
			out = append(out, [2]string{str(blk["name"]), str(blk["id"])})
		}

		return out
	}

	t.Run("is skipped, and only the retry under the served name reaches pi", func(t *testing.T) {
		h := newCtx(t)
		h.consumeFrames(append(turn("bash", "toolu_phantom"), turn("mcp__custom-tools__bash", "toolu_retry")...)...)

		if got := toolCalls(h.q); !reflect.DeepEqual(got, [][2]string{{"bash", "toolu_retry"}}) {
			t.Fatalf("tool calls = %v", got)
		}

		if !reflect.DeepEqual(h.q.turnToolCallIDs, []string{"toolu_retry"}) {
			t.Fatalf("turnToolCallIDs = %v", h.q.turnToolCallIDs)
		}

		if args := blocksOfType(h.q, "toolCall")[0]["arguments"]; !reflect.DeepEqual(
			args, map[string]any{"command": "ls", "timeout": 120},
		) {
			t.Fatalf("arguments = %v", args)
		}
	})

	t.Run("does not end the pi stream, so the turn continues into the retry", func(t *testing.T) {
		h := newCtx(t)
		h.consumeFrames(turn("Bash", "toolu_phantom")...)

		if h.q.turnSawToolCall || len(mustAs[[]any](t, h.q.turnOutput["content"])) != 0 {
			t.Fatalf("sawToolCall=%t content=%v", h.q.turnSawToolCall, h.q.turnOutput["content"])
		}

		if terminal := terminalEvents(drain(h.stream)); len(terminal) != 0 {
			t.Fatalf("terminal events = %v", terminal)
		}
	})

	// The assistant-message fallback has to make the same call, or the deadlock comes back through the other door.
	t.Run("is skipped on the assistant-message path too", func(t *testing.T) {
		h := newCtx(t)
		h.consumeFrames(map[string]any{"type": "assistant", "message": map[string]any{"content": []any{
			map[string]any{"type": "tool_use", "name": "bash", "id": "toolu_phantom", "input": map[string]any{"command": "ls"}},
			map[string]any{
				"type":  "tool_use",
				"name":  "mcp__custom-tools__bash",
				"id":    "toolu_retry",
				"input": map[string]any{"command": "ls"},
			},
		}}})

		if got := toolCalls(h.q); !reflect.DeepEqual(got, [][2]string{{"bash", "toolu_retry"}}) {
			t.Fatalf("tool calls = %v", got)
		}
	})
}

// --- unit-error-result.mjs (resultErrorText itself is pinned in ratelimit_test.go) ---

func TestARateLimitedFailure(t *testing.T) {
	rejection := map[string]any{
		"type":            "rate_limit_event",
		"rate_limit_info": map[string]any{"status": "rejected", "resetsAt": 1786141800, "rateLimitType": "five_hour"},
	}
	limitResult := map[string]any{
		"type":     "result",
		"subtype":  "success",
		"is_error": true,
		"result":   "You're out of extra usage \u00b7 resets 6:30pm (America/New_York)",
	}
	toolFailurePrefix := regexp.MustCompile(`(?i)^[\w.:@/-]+ failed (?:(?:\(exit \d+\):)|(?:with exit code \d+))(?:\s|$)`)
	rateLimit := regexp.MustCompile(`(?i)rate\s*limit`)

	t.Run("is named as a rate limit so fallback chains fire", func(t *testing.T) {
		h := newConsumeHarness(t)
		h.consumeFrames(rejection, limitResult)

		msg := str(h.q.turnOutput["errorMessage"])
		if !rateLimit.MatchString(msg) || toolFailurePrefix.MatchString(msg) {
			t.Fatalf("message = %q", msg)
		}

		if !strings.Contains(msg, mustAs[string](t, limitResult["result"])) || !strings.Contains(msg, "five_hour") {
			t.Fatalf("message = %q", msg)
		}
	})

	t.Run("labels only the failure it caused, not a later one", func(t *testing.T) {
		h := newConsumeHarness(t)
		h.consumeFrames(rejection, limitResult)
		h.q.resetTurnState(testModel) // the failure ends that query; the next one fails on its own
		h.consumeFrames(errorResultFrame())

		if got := h.q.turnOutput["errorMessage"]; got != overloaded {
			t.Fatalf("message = %v", got)
		}
	})

	t.Run("leaves an unrelated failure alone", func(t *testing.T) {
		h := newConsumeHarness(t)
		h.consumeFrames(errorResultFrame())

		if got := h.q.turnOutput["errorMessage"]; got != overloaded {
			t.Fatalf("message = %v", got)
		}
	})
}

func syntheticReport() map[string]any {
	return map[string]any{
		"type": "assistant",
		"message": map[string]any{
			"model": "<synthetic>", "content": []any{map[string]any{"type": "text", "text": overloaded}},
		},
	}
}

func TestErrorResults(t *testing.T) {
	t.Run("marks the turn errored and finalizes with an error event", func(t *testing.T) {
		h := newConsumeHarness(t)
		res := h.consumeFrames(errorResultFrame())

		var failure *resultError
		if !errors.As(res.Failure, &failure) || failure.text != overloaded {
			t.Fatalf("failure = %v", res.Failure)
		}

		if h.q.turnOutput["stopReason"] != "error" || h.q.turnOutput["errorMessage"] != overloaded {
			t.Fatalf("turn = %v", h.q.turnOutput)
		}

		h.b.finalizeCurrentStream(h.q, str(h.q.turnOutput["stopReason"]))

		terminal := terminalEvents(drain(h.stream))
		if len(terminal) != 1 || terminal[0]["type"] != "error" || terminal[0]["reason"] != "error" ||
			obj(terminal[0]["error"])["errorMessage"] != overloaded {
			t.Fatalf("terminal = %v", terminal)
		}
	})

	t.Run("does not re-emit text the synthetic assistant message already delivered", func(t *testing.T) {
		h := newConsumeHarness(t)
		h.consumeFrames(syntheticReport(), errorResultFrame())

		blocks := blocksOfType(h.q, "text")

		texts := make([]string, 0, len(blocks))
		for _, blk := range blocks {
			texts = append(texts, str(blk["text"]))
		}

		if !reflect.DeepEqual(texts, []string{overloaded}) {
			t.Fatalf("texts = %v", texts)
		}
	})

	// A consumer that fails over only before output commits cannot reach the next provider if Claude Code's own failure
	// report counts as output: only start and thinking events may precede the terminal error.
	t.Run("keeps a synthetic report off the stream, so failover is still possible", func(t *testing.T) {
		h := newConsumeHarness(t)
		h.consumeFrames(syntheticReport(), errorResultFrame())
		h.b.finalizeCurrentStream(h.q, "error")

		events := drain(h.stream)
		for _, e := range events[:len(events)-1] {
			if typ := str(e["type"]); typ != "start" && !strings.HasPrefix(typ, "thinking_") {
				t.Fatalf("synthetic report committed output: %v", eventTypes(events))
			}
		}

		last := events[len(events)-1]
		if last["type"] != "error" || obj(last["error"])["errorMessage"] != overloaded {
			t.Fatalf("last = %v", last)
		}

		if got := h.q.turnOutput["content"]; !reflect.DeepEqual(
			got, []any{map[string]any{"type": "text", "text": overloaded}},
		) {
			t.Fatalf("content = %v", got)
		}
	})

	t.Run("synthetic report after a stalled stream drops the abandoned partial blocks", func(t *testing.T) {
		h := newConsumeHarness(t)
		h.consumeFrames(
			cev(`{"type":"message_start","message":{"id":"msg_stalled"}}`),
			cev(`{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":""}}`),
			cev(`{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"Let me look"}}`),
			cev(
				`{"type":"content_block_start","index":1,"content_block":{"type":"tool_use","name":"mcp__custom-tools__bash",`+
					`"id":"toolu_dead","input":{}}}`,
			),
			cev(`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"comm"}}`),
			syntheticReport(), errorResultFrame(),
		)

		if got := h.q.turnOutput["content"]; !reflect.DeepEqual(
			got, []any{map[string]any{"type": "text", "text": overloaded}},
		) {
			t.Fatalf("content = %v", got)
		}

		if h.q.turnSawToolCall || h.q.turnStreamOpen {
			t.Fatalf("sawToolCall=%t streamOpen=%t", h.q.turnSawToolCall, h.q.turnStreamOpen)
		}
	})

	t.Run("still streams and finalizes a successful result normally", func(t *testing.T) {
		h := newConsumeHarness(t)
		h.consumeFrames(map[string]any{"type": "result", "subtype": "success", "is_error": false, "result": "done"})

		if h.q.turnOutput["stopReason"] != "stop" || h.q.turnOutput["errorMessage"] != nil {
			t.Fatalf("turn = %v", h.q.turnOutput)
		}

		if got := h.q.turnOutput["content"]; !reflect.DeepEqual(got, []any{map[string]any{"type": "text", "text": "done"}}) {
			t.Fatalf("content = %v", got)
		}

		h.b.finalizeCurrentStream(h.q, "stop")

		events := drain(h.stream)
		if last := events[len(events)-1]; last["type"] != "done" {
			t.Fatalf("events = %v", eventTypes(events))
		}

		if got := strings.Join(eventTypes(events), ","); got != "start,text_start,text_delta,text_end,done" {
			t.Fatalf("events = %s", got)
		}
	})

	// A turn that ended on a tool call has closed its pi stream, and its turnOutput is the message pi recorded (issue
	// #181). A failure arriving then still closes stdin and consumes the rate-limit rejection, but leaves that message
	// alone.
	t.Run("leaves a turn that ended on a tool call unchanged", func(t *testing.T) {
		h := newConsumeHarness(t)
		h.q.currentPiStream = nil // what the tool boundary leaves behind
		h.q.promptStream = newPromptStream()
		finalized := deepCopy(h.q.turnOutput)
		h.consumeFrames(
			map[string]any{"type": "rate_limit_event", "rate_limit_info": map[string]any{"status": "rejected"}},
			errorResultFrame(),
		)

		if !reflect.DeepEqual(h.q.turnOutput, finalized) {
			t.Fatalf("turn changed: %v", h.q.turnOutput)
		}

		err := h.q.promptStream.Push(context.Background(), userMessage("x", ""))
		if err == nil || !strings.Contains(err.Error(), "closed") {
			t.Fatalf("stdin not ended: %v", err)
		}

		if h.q.rateLimitRejection != nil {
			t.Fatal("rejection not consumed")
		}
	})

	t.Run("reports the dedicated error subtypes", func(t *testing.T) {
		h := newConsumeHarness(t)
		h.consumeFrames(
			map[string]any{"type": "result", "subtype": "error_max_turns", "is_error": true, "errors": []any{"hit the cap"}},
		)

		if h.q.turnOutput["stopReason"] != "error" || h.q.turnOutput["errorMessage"] != "hit the cap" {
			t.Fatalf("turn = %v", h.q.turnOutput)
		}
	})
}

// --- the consume loop itself ---

type panicHost struct{ recordingHost }

func (*panicHost) Notify(string, string) { panic("host exploded") }

// --- Review Focus 4 ---

func TestProcessExitWhileParkedReleasesHandler(t *testing.T) {
	h := newConsumeHarness(t, "read")
	h.q.piSessionID = "pi-exit"

	done := h.start()
	reply := h.call(t, "read", "toolu_1")
	waitParked(t, h.q, 1)

	h.client.exit(1, "boom")

	got := receive(t, reply, "the parked handler to return")
	if got.Text != "Query ended" || got.Err != "" {
		t.Fatalf("reply = %+v", got)
	}

	receive(t, done, "the consume goroutine")

	var errorEvents []map[string]any

	for _, e := range drain(h.stream) {
		if e["type"] == "error" {
			errorEvents = append(errorEvents, e)
		}
	}

	if len(errorEvents) != 1 {
		t.Fatalf("error events = %d, want exactly 1", len(errorEvents))
	}

	msg := str(obj(errorEvents[0]["error"])["errorMessage"])
	if !strings.Contains(msg, "boom") || !strings.Contains(msg, "exited with code 1") || strings.Count(msg, "boom") != 1 {
		t.Fatalf("message = %q", msg)
	}

	if len(parkedIDs(h.q)) != 0 {
		t.Fatal("a handler is still parked")
	}
}

// --- unit-finalized-immutable.mjs and the held event of unit-rate-limit.mjs ---

type lateFailure struct {
	name       string
	frames     []any
	trigger    func(h *consumeHarness)
	stopReason string
}

func lateFailures() []lateFailure {
	steerTurn := []any{
		map[string]any{
			"type":               "user",
			"parent_tool_use_id": nil,
			"isReplay":           true,
			"uuid":               "steer",
			"message":            map[string]any{"role": "user", "content": "steer"},
		},
		cev(`{"type":"message_start","message":{"id":"msg_steer","usage":{}}}`),
		cev(`{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{}}`),
		successFrame(),
	}

	return []lateFailure{
		{"an abort", nil, func(h *consumeHarness) { h.cancelQ() }, "aborted"},
		{"an SDK exception", nil, func(h *consumeHarness) { h.client.exit(1, "CLI exited") }, "error"},
		{"an error result", append([]any{errorResultFrame()}, steerTurn...), func(*consumeHarness) {}, "error"},
	}
}

func TestATurnFinalizedOnAToolCall(t *testing.T) {
	for _, failure := range lateFailures() {
		t.Run("is unchanged after "+failure.name, func(t *testing.T) {
			h := newConsumeHarness(t, "read")
			h.client.emit(toolUseFrames("toolu_1")...)
			done := h.start()

			waitFor(t, "the turn to end on its tool call", func() bool {
				h.q.mu.Lock()
				defer h.q.mu.Unlock()

				return h.q.currentPiStream == nil && h.q.turnOutput["stopReason"] == "toolUse"
			})
			h.q.mu.Lock()
			snapshot := deepCopy(h.q.turnOutput)
			h.q.mu.Unlock()
			h.client.emit(failure.frames...)
			failure.trigger(h)
			receive(t, done, "teardown")

			if !reflect.DeepEqual(h.q.turnOutput, snapshot) {
				t.Fatalf("turn changed:\n got %v\nwant %v", h.q.turnOutput, snapshot)
			}
		})
	}
}

func TestATurnStillStreaming(t *testing.T) {
	for _, failure := range lateFailures() {
		t.Run("reports "+failure.name, func(t *testing.T) {
			h := newConsumeHarness(t)
			h.client.emit(textStartFrames()...)
			done := h.start()

			waitFor(t, "the text to stream", func() bool {
				h.q.mu.Lock()
				defer h.q.mu.Unlock()

				blocks := h.q.blocksLocked()

				return len(blocks) == 1 && str(obj(blocks[0])["text"]) == "partial"
			})
			h.client.emit(failure.frames...)
			failure.trigger(h)
			receive(t, done, "teardown")

			terminal := terminalEvents(drain(h.stream))
			if len(terminal) != 1 || terminal[0]["type"] != "error" || terminal[0]["reason"] != failure.stopReason {
				t.Fatalf("terminal = %v", terminal)
			}

			if msg := obj(terminal[0]["error"])["errorMessage"]; msg == nil || msg == "" {
				t.Fatalf("no error message: %v", terminal[0])
			}
		})
	}
}

func TestAbortedQueryDropsItsHeldRateLimitEvent(t *testing.T) {
	h := newConsumeHarness(t, "read")
	h.client.emit(toolUseFrames("toolu_1")...)
	h.client.emit(map[string]any{"type": "rate_limit_event", "rate_limit_info": map[string]any{
		"status": "allowed", "rateLimitType": "five_hour",
		"unifiedWindows": map[string]any{"five_hour": map[string]any{"utilization": 0.1, "resetsAt": 1789770600}},
	}})
	done := h.start()
	// The stream ended on the tool call, so the event stays held for the next call.
	waitFor(t, "the event to be held", func() bool {
		h.q.mu.Lock()
		defer h.q.mu.Unlock()

		return h.q.heldRateLimit != nil
	})
	h.cancelQ()
	receive(t, done, "teardown")

	next := sdk.CreateAssistantMessageEventStream()
	h.b.claimCurrentPiStream(next, "next query", h.q)
	h.b.reportHeldRateLimit(h.q)

	if log := readDebugLog(t, h.agent); strings.Contains(log, "rate limit: headers") {
		t.Fatalf("the next query heard from the aborted one:\n%s", log)
	}
}

// --- the pieces around the loop ---

func TestSteerBlocks(t *testing.T) {
	b, _, _ := newTestBridge(t, false)
	user := func(content any) map[string]any { return map[string]any{"role": "user", "content": content} }
	text := func(s string) map[string]any { return map[string]any{"type": "text", "text": s} }

	got, err := b.steerBlocks([]map[string]any{{"role": "assistant"}, user("one"), user("two")})
	if err != nil || !reflect.DeepEqual(got, []any{text("one\ntwo")}) {
		t.Fatalf("text steer = %v, %v", got, err)
	}

	withImage := user([]any{text("look"), map[string]any{"type": "image", "data": "iVBOR", "mimeType": "image/png"}})
	got, err = b.steerBlocks([]map[string]any{withImage})

	want := []any{
		text("look"),
		map[string]any{
			"type": "image", "source": map[string]any{"type": "base64", "media_type": "image/png", "data": "iVBOR"},
		},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("image steer = %v, %v", got, err)
	}

	got, err = b.steerBlocks([]map[string]any{user("hi"), {"role": "assistant"}})
	if got != nil || err != nil {
		t.Fatalf("no trailing user turn = %v, %v", got, err)
	}

	_, err = b.steerBlocks([]map[string]any{user(42.0)})
	if err == nil || !strings.Contains(
		err.Error(), "malformed message from another extension",
	) {
		t.Fatalf("malformed content = %v", err)
	}
}

// An exited process and an abort both ready: the abort wins every time, as in the TypeScript.
func TestAwaitExitPrefersTheAbort(t *testing.T) {
	b, _, _ := newTestBridge(t, false)
	fc := newFakeClient()
	fc.exit(1, "boom")
	<-fc.Done()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	for range 100 {
		err := b.awaitExit(ctx, fc)
		if err != nil {
			t.Fatalf("awaitExit = %v, want the abort", err)
		}
	}
}
