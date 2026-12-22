package bridge

import "testing"

func TestObservesAssistant_TopLevelOutputOnly(t *testing.T) {
	top := func(typ, event string) map[string]any {
		return map[string]any{"parent_tool_use_id": nil, "type": typ, "event": map[string]any{"type": event}}
	}

	for _, tt := range []struct {
		frame     map[string]any
		typ       string
		synthetic bool
		want      bool
	}{
		{top("assistant", ""), "assistant", false, true},
		{top("assistant", ""), "assistant", true, false},
		{top("stream_event", "content_block_delta"), "stream_event", false, true},
		{top("stream_event", "message_start"), "stream_event", false, false},
		{map[string]any{"parent_tool_use_id": "t"}, "assistant", false, false},
		{map[string]any{}, "assistant", false, false},
	} {
		if got := observesAssistant(tt.frame, tt.typ, tt.synthetic); got != tt.want {
			t.Errorf("observes(%v) = %v", tt.frame, got)
		}
	}
}

func TestBridge_TapOpensTheNextTurnWithTheOldestSteer(t *testing.T) {
	b := New(Deps{AgentDir: t.TempDir()})
	q := newQueryContext()
	q.addPendingSteer("s1")
	q.addPendingSteer("s2")
	b.tapRecording(q, map[string]any{"type": "result"})

	if !q.sawResult || q.turnOpener != "s1" {
		t.Errorf("opener = %q", q.turnOpener)
	}

	b.incorporateTurnOpener(q)

	if len(q.pendingSteerUUIDs) != 1 || q.turnOpener != "" {
		t.Errorf("steers = %v", q.pendingSteerUUIDs)
	}
}
