package bridge

import (
	"reflect"
	"testing"
)

func TestNonStreamingFallbackAfterStalledStream(t *testing.T) {
	t.Run("delivers the fallback's tool calls to pi and ends the stream on toolUse", func(t *testing.T) {
		b, _, _ := newTestBridge(t, false)
		q, stream := newStreamContext("bash")
		play(t, b, q, append(stalledStream(t, "msg_dead"), fallbackMessage(t, "msg_fallback"))...)

		calls := blocksOfType(q, "toolCall")

		ids := make([]string, 0, len(calls))
		for _, c := range calls {
			ids = append(ids, mustAs[string](t, c["id"]))
		}

		if !reflect.DeepEqual(ids, []string{"toolu_a", "toolu_b"}) || !reflect.DeepEqual(q.turnToolCallIDs, ids) {
			t.Errorf("ids = %v, turnToolCallIDs = %v", ids, q.turnToolCallIDs)
		}

		if q.turnOutput["stopReason"] != "toolUse" || q.currentPiStream != nil {
			t.Errorf("stopReason = %v, stream attached = %v", q.turnOutput["stopReason"], q.currentPiStream != nil)
		}

		events := drain(stream)
		if last := events[len(events)-1]; last["type"] != "done" || last["reason"] != "toolUse" {
			t.Errorf("last event = %v", last)
		}
	})

	t.Run("drops the dead stream's partial blocks instead of replaying them", func(t *testing.T) {
		b, _, _ := newTestBridge(t, false)
		q, _ := newStreamContext("bash")
		play(t, b, q, append(stalledStream(t, "msg_dead"), fallbackMessage(t, "msg_fallback"))...)

		if got := blockTypes(q); !reflect.DeepEqual(got, []string{"thinking", "text", "toolCall", "toolCall"}) {
			t.Fatalf("types = %v", got)
		}

		first := q.turnOutput["content"].([]any)[0].(map[string]any)
		if first["thinking"] != "Let me look at both." || first["thinkingSignature"] != "sig" {
			t.Errorf("thinking block = %v", first)
		}

		for _, s := range blockSummary(q) {
			if s[1] == "toolu_dead" {
				t.Error("dead tool call survived")
			}
		}
	})

	t.Run("drops the dead stream when Claude Code retries it as a new stream", func(t *testing.T) {
		b, _, _ := newTestBridge(t, false)
		q, _ := newStreamContext("bash")
		play(t, b, q, stalledStream(t, "msg_dead")...)
		play(
			t, b, q,
			streamEvent(t, `{"type":"message_start","message":{"id":"msg_retry"}}`),
			streamEvent(
				t,
				`{"type":"content_block_start","index":0,"content_block":{"type":"tool_use","name":"mcp__custom-tools__bash",`+
					`"id":"toolu_retry","input":{}}}`,
			),
			streamEvent(
				t,
				`{"type":"content_block_delta","index":0,"delta":{"type":"input_json_delta",`+
					`"partial_json":"{\"command\":\"ls\"}"}}`,
			),
			streamEvent(t, `{"type":"content_block_stop","index":0}`),
			streamEvent(t, `{"type":"message_stop"}`),
		)

		want := [][]any{{"toolCall", "toolu_retry", map[string]any{"command": "ls", "timeout": 120}}}
		if got := blockSummary(q); !reflect.DeepEqual(got, want) {
			t.Errorf("blocks = %v", got)
		}

		if q.turnOutput["stopReason"] != "toolUse" {
			t.Errorf("stopReason = %v", q.turnOutput["stopReason"])
		}
	})

	t.Run("still skips the assistant message that repeats a completed stream", func(t *testing.T) {
		b, _, _ := newTestBridge(t, false)
		q, _ := newStreamContext("bash")
		play(
			t, b, q,
			streamEvent(t, `{"type":"message_start","message":{"id":"msg_1"}}`),
			streamEvent(t, `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`),
			streamEvent(t, `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hi"}}`),
			streamEvent(t, `{"type":"content_block_stop","index":0}`),
			frame(t, `{"type":"assistant","message":{"id":"msg_1","content":[{"type":"text","text":"hi"}]}}`),
			streamEvent(t, `{"type":"message_stop"}`),
		)

		blocks := blocksOfType(q, "text")
		if len(blocks) != 1 || blocks[0]["text"] != "hi" {
			t.Errorf("blocks = %v", blocks)
		}
	})
}

func TestSyntheticAssistantMessageEmitsNoEvents(t *testing.T) {
	b, _, _ := newTestBridge(t, false)
	q, stream := newStreamContext("bash")
	play(t, b, q, stalledStream(t, "msg_dead")...)
	drain(stream) // Events pops what it returns, so later calls see only new events.
	play(
		t,
		b,
		q,
		frame(
			t,
			`{"type":"assistant","message":{"model":"<synthetic>","id":"s","content":[{"type":"text","text":"API Error: `+
				`529"}],"usage":{"input_tokens":3}}}`,
		),
	)

	if n := len(drain(stream)); n != 0 {
		t.Errorf("synthetic report pushed %d events", n)
	}

	if got := blockTypes(q); !reflect.DeepEqual(got, []string{"text"}) {
		t.Errorf("types = %v", got)
	}

	if usageOf(q.turnOutput)["input"] != 3 {
		t.Errorf("input = %v", usageOf(q.turnOutput)["input"])
	}
}

func TestFallbackMessageEmitsExactEvents(t *testing.T) {
	b, _, _ := newTestBridge(t, false)
	q, stream := newStreamContext("bash")
	play(t, b, q, fallbackMessage(t, "msg_fallback"))

	events := drain(stream)

	want := seq(ev{"start", -1},
		ev{"thinking_start", 0}, ev{"thinking_delta", 0}, ev{"thinking_end", 0},
		ev{"text_start", 1}, ev{"text_delta", 1}, ev{"text_end", 1},
		ev{"toolcall_start", 2}, ev{"toolcall_end", 2},
		ev{"toolcall_start", 3}, ev{"toolcall_end", 3},
		ev{"done", -1})
	if got := gotSeq(events); !reflect.DeepEqual(got, want) {
		t.Fatalf("events = %v\nwant     %v", got, want)
	}

	byType := func(typ string, n int) map[string]any {
		for _, e := range events {
			if e["type"] == typ {
				if n == 0 {
					return e
				}

				n--
			}
		}

		t.Fatalf("no %s event", typ)

		return nil
	}
	if byType(
		"thinking_delta", 0,
	)["delta"] != "Let me look at both." || byType("thinking_end", 0)["content"] != "Let me look at both." {
		t.Errorf("thinking events = %v / %v", byType("thinking_delta", 0), byType("thinking_end", 0))
	}

	if byType("text_delta", 0)["delta"] != "Reading the log." || byType("text_end", 0)["content"] != "Reading the log." {
		t.Errorf("text events = %v / %v", byType("text_delta", 0), byType("text_end", 0))
	}
	// mapToolArgs gives bash its default timeout.
	wantArgs := []any{map[string]any{"command": "ls", "timeout": 120}, map[string]any{"command": "pwd", "timeout": 120}}
	if got := toolCallEnds(events); !reflect.DeepEqual(got, wantArgs) {
		t.Errorf("toolcall_end arguments = %v", got)
	}

	if id := mustAs[map[string]any](t, byType("toolcall_end", 1)["toolCall"])["id"]; id != "toolu_b" {
		t.Errorf("second call id = %v", id)
	}
}
