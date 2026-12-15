package bridge

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/convert"
)

func TestConsumeLoop(t *testing.T) {
	t.Run("captures the session id of the init frame", func(t *testing.T) {
		h := newConsumeHarness(t)

		res := h.consumeFrames(map[string]any{"type": "system", "subtype": "init", "session_id": "cc-session"})
		if res.CapturedSessionID != "cc-session" || res.Failure != nil {
			t.Fatalf("res = %+v", res)
		}
	})

	t.Run("keeps the captured session id when a later init frame has none", func(t *testing.T) {
		h := newConsumeHarness(t)

		res := h.consumeFrames(
			map[string]any{"type": "system", "subtype": "init", "session_id": "cc-session"},
			map[string]any{"type": "system", "subtype": "init"},
			map[string]any{"type": "system", "subtype": "init", "session_id": ""},
		)
		if res.CapturedSessionID != "cc-session" {
			t.Fatalf("captured = %q", res.CapturedSessionID)
		}
	})

	// Claude Code can cancel a tools/call and issue another under the same tool use id; the cancelled handler must take
	// only its own entry with it.
	t.Run("a cancelled tool call leaves a later call's parked entry alone", func(t *testing.T) {
		h := newConsumeHarness(t)
		handler := h.b.toolCallHandler(h.q, "read")
		firstCtx, cancelFirst := context.WithCancel(context.Background())

		firstDone := make(chan struct{})
		go func() { defer close(firstDone); _, _ = handler(firstCtx, "toolu_1", nil) }()

		waitParked(t, h.q, 1)
		h.q.mu.Lock()
		firstReply := h.q.pendingToolCalls["toolu_1"].reply
		h.q.mu.Unlock()

		second := make(chan convert.McpResult, 1)

		go func() { r, _ := handler(context.Background(), "toolu_1", nil); second <- r }()

		waitFor(t, "the second call to park", func() bool {
			h.q.mu.Lock()
			defer h.q.mu.Unlock()

			return h.q.pendingToolCalls["toolu_1"].reply != firstReply
		})
		cancelFirst()
		<-firstDone

		h.b.deliverToolResults(
			context.Background(),
			nil,
			h.q,
			[]convert.McpResult{{ToolCallID: "toolu_1", Content: convert.McpContent{{"type": "text", "text": "file"}}}},
			nil,
			nil,
		)

		if got := receive(t, second, "the second call's result"); got.Content[0]["text"] != "file" {
			t.Fatalf("result = %+v", got)
		}
	})

	t.Run("skips a malformed frame and keeps consuming", func(t *testing.T) {
		h := newConsumeHarness(t)
		h.consumeFrames(
			"not json", map[string]any{"type": "result", "subtype": "success", "is_error": false, "result": "done"},
		)

		if got := h.q.turnOutput["content"]; !reflect.DeepEqual(got, []any{map[string]any{"type": "text", "text": "done"}}) {
			t.Fatalf("content = %v", got)
		}
	})

	t.Run("hands every recorded rate_limit_event to the held-event report", func(t *testing.T) {
		h := newConsumeHarness(t)
		frames := readFrames(t, fixtureDir+"text.jsonl")
		events := 0

		all := make([]any, 0, len(frames))

		for _, f := range frames {
			if f["type"] == "rate_limit_event" {
				events++
			}

			all = append(all, f)
		}

		if events == 0 {
			t.Fatal("the fixture should carry rate_limit_event frames")
		}

		h.consumeFrames(all...)

		log := readDebugLog(t, h.agent)
		if got := strings.Count(log, "consumeQuery: rate_limit_event"); got != events {
			t.Fatalf("rate_limit_event lines = %d, want %d", got, events)
		}

		if got := strings.Count(log, "rate limit: headers"); got != events {
			t.Fatalf("reported = %d, want %d", got, events)
		}

		if h.q.turnOutput["stopReason"] != "stop" {
			t.Fatalf("turn = %v", h.q.turnOutput)
		}
	})

	t.Run("a panic in bridge code becomes one error event and never escapes", func(t *testing.T) {
		h := newConsumeHarness(t)
		h.host = &recordingHost{}
		panicking := &panicHost{}
		done := make(chan struct{})

		h.client.emit(map[string]any{"type": "rate_limit_event", "rate_limit_info": map[string]any{"status": "rejected"}})

		go func() { defer close(done); h.b.runConsume(h.ctx, panicking, h.q, h.client, nil) }()

		h.started = append(h.started, done)
		receive(t, done, "the consume goroutine")

		terminal := terminalEvents(drain(h.stream))
		if len(terminal) != 1 || terminal[0]["type"] != "error" || !strings.Contains(
			str(obj(terminal[0]["error"])["errorMessage"]), "internal error",
		) {
			t.Fatalf("terminal = %v", terminal)
		}
	})
}

func TestResolveMcpTools(t *testing.T) {
	piContext := map[string]any{"tools": []any{
		map[string]any{"name": "Read", "description": "r"},
		map[string]any{"name": "bash", "description": "b"},
	}}

	set := resolveMcpTools(piContext, nil)

	tools, toSDK, toPi := set.served, set.toSdk, set.toPi
	if len(tools) != 2 || tools[0]["name"] != "Read" {
		t.Fatalf("tools = %v", tools)
	}

	wantSDK := map[string]string{
		"Read": "mcp__custom-tools__Read", "read": "mcp__custom-tools__Read", "bash": "mcp__custom-tools__bash",
	}

	wantPi := map[string]string{
		"mcp__custom-tools__Read": "Read", "mcp__custom-tools__read": "Read", "mcp__custom-tools__bash": "bash",
	}
	if !reflect.DeepEqual(toSDK, wantSDK) || !reflect.DeepEqual(toPi, wantPi) {
		t.Fatalf("maps = %v / %v", toSDK, toPi)
	}

	if tools := resolveMcpTools(map[string]any{}, nil).served; len(tools) != 0 {
		t.Fatalf("tools = %v", tools)
	}
}
