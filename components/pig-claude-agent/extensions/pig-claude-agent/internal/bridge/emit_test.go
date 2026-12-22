package bridge

import "testing"

func TestQueryContext_StepBlockConverts(t *testing.T) {
	q := openQuery()

	for _, tt := range []struct {
		in   map[string]any
		want string
		ok   bool
	}{
		{map[string]any{"type": "text", "text": "x"}, "text", true},
		{map[string]any{"type": "text", "text": ""}, "text", false},
		{map[string]any{"type": "thinking", "signature": "s"}, "thinking", true},
		{map[string]any{"type": "tool_use", "name": "mcp__custom-tools__read"}, "toolCall", true},
		{map[string]any{"type": "tool_use", "name": "Task"}, "", false},
		{map[string]any{"type": "other"}, "", false},
	} {
		got, ok := q.stepBlockLocked(tt.in)
		if ok != tt.ok || (ok && got["type"] != tt.want) {
			t.Errorf("step(%v) = %v, %v", tt.in, got, ok)
		}
	}
}

func TestBridge_EmissionWithoutAMessageIDIsAGap(t *testing.T) {
	b := New(Deps{AgentDir: t.TempDir()})
	q := openQuery()
	b.recordAssistantEmissionLocked(q)

	if !q.recording.HasGaps() {
		t.Error("no gap was recorded")
	}
}
