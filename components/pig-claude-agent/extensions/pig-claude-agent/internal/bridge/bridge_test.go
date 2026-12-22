package bridge

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestBridge_TextTurnsReuseThenRebuildTheSession(t *testing.T) {
	h := newHarness(t)
	h.script = func(n int, c *fakeClient) { h.textProcess(n, c, "answer") }

	first := h.turn(t.Context(), user("hi"))
	if textOf(first) != "answer" || first["stopReason"] != "stop" {
		t.Fatalf("first = %v", first)
	}

	h.b.queries.Wait()

	state, rejected, err := LoadSessionState(h.b.deps.AgentDir, "pi-1")
	if err != nil || state == nil || len(state.Digests) != 2 {
		t.Fatalf("state = %+v, %q, %v", state, rejected, err)
	}

	opts := h.client(0).opts
	if opts.Resume != "" || opts.SessionID != state.CCSessionID || opts.Cwd != h.host.cwd {
		t.Errorf("first launch = %+v", opts)
	}

	assertResumes(h, first, state.CCSessionID)
}

// assertResumes continues the conversation, then edits its history: the first resumes the session, the second does not.
func assertResumes(h *harness, first map[string]any, ccSessionID string) {
	t := h.t
	t.Helper()

	h.turn(t.Context(), user("hi"), first, user("again"))
	h.b.queries.Wait()

	if got := h.client(1).opts; got.Resume != ccSessionID || got.SessionID != "" {
		t.Errorf("an unchanged history launched resume=%q session=%q", got.Resume, got.SessionID)
	}

	h.turn(t.Context(), user("edited"), first, user("more"))

	if got := h.client(2).opts; got.Resume == ccSessionID || got.Resume == "" {
		t.Errorf("an edited history resumed %q", got.Resume)
	}
}

func TestBridge_ToolCallParksAndResumes(t *testing.T) {
	h := newHarness(t)
	served := make(chan string, 1)

	h.script = func(_ int, c *fakeClient) {
		<-c.written
		c.send(messageStart("m1"), streamEvent(map[string]any{
			"type": "content_block_start", "index": 0,
			"content_block": map[string]any{"type": "tool_use", "id": "t1", "name": "mcp__custom-tools__read"},
		}), streamEvent(map[string]any{
			"type": "content_block_delta", "index": 0,
			"delta": map[string]any{"type": "input_json_delta", "partial_json": `{"file_path":"/a"}`},
		}), streamEvent(map[string]any{"type": "content_block_stop", "index": 0}))
		c.send(messageEnd("tool_use")...)

		reply, _, err := c.handlers.OnMcpMessage(t.Context(), "custom-tools", json.RawMessage(
			`{"id":1,"method":"tools/call","params":{"name":"read","_meta":{"claudecode/toolUseId":"t1"}}}`))
		if err != nil {
			t.Error(err)
		}

		served <- string(reply)

		c.reply("m2", "done")
		<-c.ended
		c.exit()
	}

	first := h.turn(t.Context(), user("read it"))
	call := obj(list(first["content"])[0])

	if first["stopReason"] != "toolUse" || call["name"] != "read" || obj(call["arguments"])["path"] != "/a" {
		t.Fatalf("first = %v", first)
	}

	result := map[string]any{"role": "toolResult", "toolCallId": "t1", "toolName": "read", "content": "contents"}
	second := h.turn(t.Context(), user("read it"), first, result)

	if textOf(second) != "done" || second["stopReason"] != "stop" {
		t.Errorf("second = %v", second)
	}

	select {
	case got := <-served:
		if !json.Valid([]byte(got)) || !strings.Contains(got, "contents") {
			t.Errorf("MCP reply = %s", got)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the MCP handler was never answered")
	}

	if len(h.spawns) != 1 {
		t.Errorf("spawns = %d", len(h.spawns))
	}
}

func TestBridge_ErrorResultFailsTheStream(t *testing.T) {
	h := newHarness(t)
	h.script = func(_ int, c *fakeClient) {
		<-c.written
		c.send(
			map[string]any{"type": "rate_limit_event", "rate_limit_info": map[string]any{
				"status": "rejected", "rateLimitType": "five_hour",
			}},
			map[string]any{"type": "result", "subtype": "error_during_execution", "errors": []any{"broke"}},
		)
		<-c.ended
		c.exit()
	}

	got := h.turn(t.Context(), user("hi"))
	message := str(got["errorMessage"])

	quota := strings.Contains(message, "quota exceeded")
	if got["stopReason"] != "error" || !quota || !strings.Contains(message, "broke") {
		t.Errorf("result = %v", got)
	}

	if len(h.host.notices) == 0 {
		t.Error("the rate limit was not notified")
	}
}

func TestBridge_AbortEndsTheStream(t *testing.T) {
	h := newHarness(t)
	ctx, cancel := context.WithCancel(t.Context())

	h.script = func(_ int, c *fakeClient) {
		<-c.written
		c.send(messageStart("m1"))
		cancel()
		<-c.done
		close(c.frames)
	}

	got := h.turn(ctx, user("hi"))
	if got["stopReason"] != "aborted" {
		t.Errorf("result = %v", got)
	}

	h.b.queries.Wait()

	if live := h.b.liveContexts(); len(live) != 0 {
		t.Errorf("contexts left = %d", len(live))
	}
}

func TestBridge_SummaryCallRunsIsolated(t *testing.T) {
	h := newHarness(t)
	h.script = func(_ int, c *fakeClient) {
		<-c.written
		c.send(map[string]any{"type": "result", "subtype": "success", "result": "summary"})
		<-c.ended
		c.exit()
	}

	stream, err := h.b.StreamSimple(t.Context(), h.host, map[string]any{"id": "claude-opus-4-8"},
		map[string]any{"messages": []any{user("summarize")}}, map[string]any{"cacheRetention": "none"})
	if err != nil {
		t.Fatal(err)
	}

	if got := stream.Result(); textOf(got) != "summary" {
		t.Errorf("result = %v", got)
	}

	opts := h.client(0).opts
	if !opts.NoSessionPersistence || opts.MaxTurns != 1 || len(opts.Tools) != 0 {
		t.Errorf("options = %+v", opts)
	}
}
