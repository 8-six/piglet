package bridge

import (
	"reflect"
	"slices"
	"testing"
)

func assistantFrame(uuid, id string, parent any, content ...any) map[string]any {
	return map[string]any{
		"type": "assistant", "uuid": uuid, "parent_tool_use_id": parent,
		"message": map[string]any{"id": id, "content": content},
	}
}

func tapText(s string) map[string]any { return map[string]any{"type": "text", "text": s} }

func TestTopLevelIsAFrameOfTheMainConversation(t *testing.T) {
	tests := []struct {
		name  string
		frame map[string]any
		want  bool
	}{
		{"null parent", map[string]any{"parent_tool_use_id": nil}, true},
		{"a subagent's frame", map[string]any{"parent_tool_use_id": "toolu_1"}, false},
		{"no parent key", map[string]any{}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := topLevel(tt.frame); got != tt.want {
				t.Errorf("topLevel = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestIncorporateDropsAPendingSteerOnce(t *testing.T) {
	b := New(Deps{})
	q := newQueryContext()
	q.addPendingSteer("u1")
	q.addPendingSteer("u2")

	if !b.incorporate(q, "u1") || !slices.Equal(q.pendingSteerUUIDs, []string{"u2"}) {
		t.Fatalf("pending after u1: %v", q.pendingSteerUUIDs)
	}

	if b.incorporate(q, "u1") {
		t.Error("a steer already incorporated was reported pending again")
	}
}

func TestTapRecordingCollectsTheBlocksOfEachAssistantMessageOnce(t *testing.T) {
	b := New(Deps{})
	q := newQueryContext()

	frame := assistantFrame(
		"a1", "msg_1", nil, tapText("hello"), map[string]any{"type": "thinking", "thinking": "hm", "signature": "sig"},
	)
	b.tapRecording(q, frame)
	b.tapRecording(q, frame) // the same uuid echoed again

	step := q.assistantSteps["msg_1"]
	if step == nil || q.lastAssistantMessageID != "msg_1" {
		t.Fatalf("steps = %v, last %q", q.assistantSteps, q.lastAssistantMessageID)
	}

	want := []any{
		map[string]any{"type": "text", "text": "hello"},
		map[string]any{"type": "thinking", "thinking": "hm", "thinkingSignature": "sig"},
	}
	if !reflect.DeepEqual(step.content, want) {
		t.Errorf("content = %v, want %v", step.content, want)
	}
}

func TestTapRecordingIgnoresSubagentSyntheticAndAbortedFrames(t *testing.T) {
	b := New(Deps{})
	q := newQueryContext()

	b.tapRecording(q, assistantFrame("a1", "msg_sub", "toolu_1", tapText("sub")))

	synthetic := assistantFrame("a2", "msg_syn", nil, tapText("syn"))
	mustAs[map[string]any](t, synthetic["message"])["model"] = "<synthetic>"
	b.tapRecording(q, synthetic)

	aborted := assistantFrame("a3", "msg_abort", nil, tapText("abort"))
	aborted["aborted"] = true
	b.tapRecording(q, aborted)

	if len(q.assistantSteps) != 0 {
		t.Errorf("steps = %v, want none", q.assistantSteps)
	}
}

// Claude Code never replays an opening input that holds its own tags, so the turn's first output stands for it.
func TestTapRecordingAcknowledgesTheTurnOpenerAtTheFirstOutput(t *testing.T) {
	b := New(Deps{})
	q := newQueryContext()
	q.addPendingSteer("u1")

	b.tapRecording(q, map[string]any{"type": "result"})

	if !q.sawResult || q.turnOpener != "u1" {
		t.Fatalf("after a result: saw %t, opener %q", q.sawResult, q.turnOpener)
	}

	b.tapRecording(q, assistantFrame("a1", "msg_1", "toolu_sub", tapText("sub output")))

	if len(q.pendingSteerUUIDs) != 1 {
		t.Fatalf("a subagent's output acknowledged the opener: %v", q.pendingSteerUUIDs)
	}

	b.tapRecording(q, assistantFrame("a2", "msg_2", nil, tapText("answer")))

	if len(q.pendingSteerUUIDs) != 0 || q.turnOpener != "" {
		t.Errorf("pending %v, opener %q after the first output", q.pendingSteerUUIDs, q.turnOpener)
	}
}

func TestTapRecordingAcknowledgesAReplayedSteer(t *testing.T) {
	b := New(Deps{})
	q := newQueryContext()
	q.addPendingSteer("u1")

	b.tapRecording(q, map[string]any{
		"type": "user", "uuid": "u1", "isReplay": true, "parent_tool_use_id": nil,
		"message": map[string]any{"content": []any{}},
	})

	if len(q.pendingSteerUUIDs) != 0 {
		t.Errorf("pending = %v after the echo of u1", q.pendingSteerUUIDs)
	}
}

func TestFinishedToolArgsComeFromTheCompletedBlock(t *testing.T) {
	q := newQueryContext()
	q.turnStreamMessageID = "msg_1"
	q.assistantSteps["msg_1"] = &assistantStep{content: []any{
		map[string]any{"type": "toolCall", "id": "t1", "arguments": map[string]any{"limit": 5}},
	}}

	if got := q.finishedToolArgsLocked("t1"); !reflect.DeepEqual(got, map[string]any{"limit": 5}) {
		t.Errorf("args = %v", got)
	}

	if q.finishedToolArgsLocked("t2") != nil {
		t.Error("an unknown tool call had arguments")
	}

	q.turnStreamMessageID = "none"

	if q.finishedToolArgsLocked("t1") != nil {
		t.Error("a message with no step had arguments")
	}
}
