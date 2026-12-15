package bridge

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/ccproto"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/convert"
)

func TestToolResultQueue(t *testing.T) {
	tools := []string{"alpha", "beta", "gamma"}
	start := func(t *testing.T, ids ...string) *consumeHarness {
		t.Helper()

		h := newConsumeHarness(t, tools...)
		h.q.turnToolCallIDs = ids

		return h
	}
	deliver := func(h *consumeHarness, results ...convert.McpResult) {
		h.b.deliverToolResults(context.Background(), h.host, h.q, results, nil, nil)
	}

	t.Run("hands a handler the result that arrived before it, isError included", func(t *testing.T) {
		h := start(t, "toolu_1")
		deliver(h, mcpResult("toolu_1", "early", true))

		if got := queuedIDs(h.q); !reflect.DeepEqual(got, []string{"toolu_1"}) {
			t.Fatalf("queued = %v", got)
		}

		reply := receive(t, h.call(t, "alpha", "toolu_1"), "reply")
		if reply.Text != "early" || !reply.IsError {
			t.Fatalf("reply = %+v", reply)
		}

		if len(queuedIDs(h.q)) != 0 {
			t.Fatal("queue not drained")
		}
	})

	t.Run("parks a handler that arrives before its result, then releases it", func(t *testing.T) {
		h := start(t, "toolu_1")
		call := h.call(t, "alpha", "toolu_1")
		waitParked(t, h.q, 1)
		h.q.mu.Lock()
		name := h.q.pendingToolCalls["toolu_1"].ToolName
		h.q.mu.Unlock()

		if name != "alpha" {
			t.Fatalf("parked tool = %q", name)
		}

		deliver(h, mcpResult("toolu_1", "late", false))

		reply := receive(t, call, "reply")
		if reply.Text != "late" || reply.IsError {
			t.Fatalf("reply = %+v", reply)
		}

		if len(parkedIDs(h.q)) != 0 {
			t.Fatal("handler still parked")
		}
	})

	t.Run("pairs parallel calls by tool_use id, not by call or delivery order", func(t *testing.T) {
		h := start(t, "toolu_1", "toolu_2", "toolu_3")
		third := h.call(t, "gamma", "toolu_3")
		first := h.call(t, "alpha", "toolu_1")
		second := h.call(t, "beta", "toolu_2")
		waitParked(t, h.q, 3)
		deliver(h, mcpResult("toolu_2", "r2", false), mcpResult("toolu_3", "r3", false), mcpResult("toolu_1", "r1", false))

		for _, c := range []struct {
			ch   <-chan toolReply
			want string
		}{{first, "r1"}, {second, "r2"}, {third, "r3"}} {
			if got := receive(t, c.ch, "reply").Text; got != c.want {
				t.Fatalf("reply = %q, want %q", got, c.want)
			}
		}

		if len(parkedIDs(h.q)) != 0 || len(queuedIDs(h.q)) != 0 {
			t.Fatal("maps not empty")
		}
	})

	t.Run("moves an id between the maps without ever holding it in both", func(t *testing.T) {
		h := start(t, "toolu_1", "toolu_2")
		assertDisjoint := func() {
			for _, id := range parkedIDs(h.q) {
				for _, queued := range queuedIDs(h.q) {
					if id == queued {
						t.Fatalf("%s is in both maps", id)
					}
				}
			}
		}
		one := h.call(t, "alpha", "toolu_1") // parks
		waitParked(t, h.q, 1)
		assertDisjoint()
		deliver(h, mcpResult("toolu_1", "r1", false)) // releases it rather than queueing

		if got := receive(t, one, "reply").Text; got != "r1" {
			t.Fatalf("reply = %q", got)
		}

		if len(queuedIDs(h.q)) != 0 {
			t.Fatal("result queued although a handler was waiting")
		}

		deliver(h, mcpResult("toolu_2", "r2", false)) // queues: no handler yet

		if got := queuedIDs(h.q); !reflect.DeepEqual(got, []string{"toolu_2"}) {
			t.Fatalf("queued = %v", got)
		}

		assertDisjoint()

		if got := receive(t, h.call(t, "beta", "toolu_2"), "reply").Text; got != "r2" { // claims it from the queue
			t.Fatalf("reply = %q", got)
		}

		if len(queuedIDs(h.q)) != 0 || len(parkedIDs(h.q)) != 0 {
			t.Fatal("maps not empty")
		}
	})

	t.Run("leaves only the unanswered handler parked when a result never arrives", func(t *testing.T) {
		h := start(t, "toolu_1", "toolu_2")
		answered := h.call(t, "alpha", "toolu_1")
		h.call(t, "beta", "toolu_2") // never gets a result
		waitParked(t, h.q, 2)
		deliver(h, mcpResult("toolu_1", "r1", false))

		if got := receive(t, answered, "reply").Text; got != "r1" {
			t.Fatalf("reply = %q", got)
		}

		if got := parkedIDs(h.q); !reflect.DeepEqual(got, []string{"toolu_2"}) {
			t.Fatalf("parked = %v", got)
		}
	})
}

func TestAbandoningAQuery(t *testing.T) {
	t.Run("answers every parked handler and forgets queued results", func(t *testing.T) {
		h := newConsumeHarness(t, "alpha", "beta", "gamma")
		one, two := h.call(t, "alpha", "toolu_1"), h.call(t, "beta", "toolu_2")
		waitParked(t, h.q, 2)
		h.b.deliverToolResults(context.Background(), h.host, h.q, []convert.McpResult{mcpResult("toolu_3", "r3",
			false)}, nil, nil) // queued, no handler ever came

		h.q.releasePendingToolCalls("Query ended")

		if got := receive(t, one, "reply").Text; got != "Query ended" {
			t.Fatalf("reply = %q", got)
		}

		if got := receive(t, two, "reply").Text; got != "Query ended" {
			t.Fatalf("reply = %q", got)
		}

		if len(parkedIDs(h.q)) != 0 || len(queuedIDs(h.q)) != 0 {
			t.Fatal("a result nobody claimed must not outlive its query")
		}
	})

	// The abort race: the user aborts while delivery is parked on the steer's write ack. Failing the prompt stream
	// unwedges that wait.
	t.Run("unwedges a delivery parked on the steer ack, leaving no handler waiting", func(t *testing.T) {
		h := newConsumeHarness(t, "alpha")
		call := h.call(t, "alpha", "toolu_1")
		waitParked(t, h.q, 1)

		// Real stream, no consumer: the push parks exactly as when the CLI stops reading stdin.
		h.q.promptStream = newPromptStream()

		delivered := make(chan struct{})
		go func() {
			defer close(delivered)

			h.b.deliverToolResults(
				context.Background(),
				h.host,
				h.q,
				[]convert.McpResult{mcpResult("toolu_1", "r1", false)},
				[]any{map[string]any{"type": "text", "text": "stop"}},
				nil,
			)
		}()

		select {
		case <-delivered:
			t.Fatal("delivery must still be parked on the ack")
		case <-time.After(30 * time.Millisecond):
		}

		if len(parkedIDs(h.q)) != 1 {
			t.Fatal("handler released before the steer was acknowledged")
		}

		h.b.drainForAbort(h.q)

		receive(t, delivered, "delivery to return") // returns rather than failing: the steer is lost, not the turn

		if got := receive(t, call, "reply").Text; got != "Operation aborted" {
			t.Fatalf("reply = %q", got)
		}

		if len(parkedIDs(h.q)) != 0 {
			t.Fatal("handler still parked")
		}
	})
}

func TestDeliveringAnExtractedTurnToItsHandlers(t *testing.T) {
	h := newConsumeHarness(t, "alpha", "beta")
	beta := h.call(t, "beta", "toolu_2")
	alpha := h.call(t, "alpha", "toolu_1")
	waitParked(t, h.q, 2)

	results, _ := convert.ExtractAllToolResults([]map[string]any{
		{"role": "user", "content": "prompt"},
		{"role": "assistant", "content": []any{
			map[string]any{"type": "toolCall", "id": "toolu_1"}, map[string]any{"type": "toolCall", "id": "toolu_2"},
		}},
		{"role": "toolResult", "toolCallId": "toolu_1", "content": "read the file"},
		{"role": "user", "content": "steer"},
		{"role": "toolResult", "toolCallId": "toolu_2", "content": "ran the command"},
	})
	h.b.deliverToolResults(context.Background(), h.host, h.q, results, nil, nil)

	if got := receive(t, alpha, "reply").Text; got != "read the file" {
		t.Fatalf("alpha = %q", got)
	}

	if got := receive(t, beta, "reply").Text; got != "ran the command" {
		t.Fatalf("beta = %q", got)
	}

	if len(parkedIDs(h.q)) != 0 {
		t.Fatal("every handler for the turn must be released")
	}
}

// --- unit-deliver-tool-results.mjs ---

func TestDeliverToolResults(t *testing.T) {
	steerText := []any{map[string]any{"type": "text", "text": "actually stop"}}

	type setup struct {
		b    *Bridge
		q    *QueryContext
		fc   *fakeClient
		rec  *recorder
		stop func()
	}
	// newDelivery wires a prompt stream to a fake client through the real writer goroutine.
	newDelivery := func(t *testing.T, behavior string) *setup {
		t.Helper()

		b, _, _ := newTestBridge(t, false)
		s := &setup{b: b, q: newQueryContext(), fc: newFakeClient(), rec: &recorder{}}

		t.Cleanup(func() { _ = s.fc.Close(context.Background()) })

		s.fc.onWrite = func(msg ccproto.UserMessage) error {
			var labels []string

			for _, blk := range msg.Content.([]any) {
				m := blk.(map[string]any)
				if text, ok := m["text"].(string); ok {
					labels = append(labels, text)
				} else {
					labels = append(labels, "["+mustAs[string](t, m["type"])+"]")
				}
			}

			s.rec.add("push:" + strings.Join(labels, ","))

			if behavior == "reject" {
				s.rec.add("push-rejected")

				return errors.New("prompt stream closed") //nolint:err113 // test double; the text is the point
			}
			// The ack is the ordering boundary: the writer has only finished with the message once it comes back for
			// the next one.
			time.Sleep(5 * time.Millisecond)
			s.rec.add("ack")

			return nil
		}
		s.q.promptStream = newPromptStream()
		ctx, cancel := context.WithCancel(context.Background())

		done := make(chan struct{})
		go func() { defer close(done); b.pumpPrompt(ctx, s.fc, s.q.promptStream) }()

		s.stop = func() { s.q.promptStream.End(); <-done; cancel() }
		t.Cleanup(s.stop)

		return s
	}
	handler := func(s *setup, name string) PendingToolCall {
		return PendingToolCall{ToolName: name, Resolve: func(convert.McpResult) { s.rec.add("resolve:" + name) }}
	}
	deliver := func(s *setup, results []convert.McpResult, steer []any) {
		s.b.deliverToolResults(context.Background(), nil, s.q, results, steer, nil)
	}
	result := func(id string) convert.McpResult { return mcpResult(id, "ok", false) }

	t.Run("writes the steer to stdin before releasing any tool result", func(t *testing.T) {
		s := newDelivery(t, "ack")
		s.q.pendingToolCalls["call-1"] = handler(s, "read")
		s.q.pendingToolCalls["call-2"] = handler(s, "bash")
		deliver(s, []convert.McpResult{result("call-1"), result("call-2")}, steerText)

		want := []string{"push:actually stop", "ack", "resolve:read", "resolve:bash"}
		if got := s.rec.list(); !reflect.DeepEqual(got, want) {
			t.Fatalf("order = %v, want %v", got, want)
		}
	})

	t.Run("sends the steer with priority next so CC drains it at the tool boundary", func(t *testing.T) {
		s := newDelivery(t, "ack")
		s.q.pendingToolCalls["call-1"] = handler(s, "read")
		deliver(s, []convert.McpResult{result("call-1")}, steerText)

		sent := s.fc.writes()
		if len(sent) != 1 || sent[0].Priority != "next" || !reflect.DeepEqual(sent[0].Content, steerText) {
			t.Fatalf("sent = %+v", sent)
		}

		if !uuidPattern.MatchString(sent[0].UUID) {
			t.Fatalf("uuid = %q", sent[0].UUID)
		}
	})

	t.Run("keeps image blocks in the steer", func(t *testing.T) {
		s := newDelivery(t, "ack")
		withImage := []any{
			map[string]any{"type": "text", "text": "look at this"},
			map[string]any{
				"type": "image", "source": map[string]any{"type": "base64", "media_type": "image/png", "data": "iVBOR"},
			},
		}
		deliver(s, nil, withImage)

		if sent := s.fc.writes(); len(sent) != 1 || !reflect.DeepEqual(sent[0].Content, withImage) {
			t.Fatalf("sent = %+v", sent)
		}
	})

	t.Run("queues a result whose handler has not arrived yet", func(t *testing.T) {
		b, _, _ := newTestBridge(t, false)
		q := newQueryContext()
		b.deliverToolResults(context.Background(), nil, q, []convert.McpResult{result("call-late")}, nil, nil)

		if q.pendingResults["call-late"].ToolCallID != "call-late" || len(q.pendingToolCalls) != 0 {
			t.Fatalf("pending = %v / %v", q.pendingResults, q.pendingToolCalls)
		}
	})

	t.Run("pairs results to handlers by tool_use id, not arrival order", func(t *testing.T) {
		s := newDelivery(t, "ack")
		s.q.pendingToolCalls["call-1"] = handler(s, "read")
		s.q.pendingToolCalls["call-2"] = handler(s, "bash")
		deliver(s, []convert.McpResult{result("call-2"), result("call-1")}, nil)

		want := []string{"resolve:bash", "resolve:read"}
		if got := s.rec.list(); !reflect.DeepEqual(got, want) {
			t.Fatalf("order = %v, want %v", got, want)
		}
	})

	t.Run("warns when handlers are still waiting after delivery", func(t *testing.T) {
		s := newDelivery(t, "ack")
		host := &recordingHost{}
		s.q.pendingToolCalls["call-1"] = handler(s, "read")
		s.b.deliverToolResults(context.Background(), host, s.q, []convert.McpResult{result("other")}, nil, nil)

		if len(host.notices) != 1 || !strings.Contains(host.notices[0], "1 tool handler(s) still waiting") {
			t.Fatalf("notices = %v", host.notices)
		}
	})
}

// --- unit-queued-steer.mjs ---
