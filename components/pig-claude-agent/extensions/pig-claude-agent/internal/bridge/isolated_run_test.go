package bridge

import "testing"

func TestIsolatedReply_PrefersTheResultText(t *testing.T) {
	r := isolatedReply{assistantText: "streamed"}
	r.takeResult(map[string]any{"subtype": "success"})

	if r.finalText != "streamed" {
		t.Errorf("reply = %+v", r)
	}

	r.takeResult(map[string]any{"subtype": "success", "result": "final"})

	b := New(Deps{AgentDir: t.TempDir()})
	if got := b.isolatedResult(nil, r); got["type"] != "done" {
		t.Errorf("result = %v", got)
	}

	r.takeResult(map[string]any{"subtype": "max_turns"})

	for _, reply := range []isolatedReply{r, {}} {
		if got := b.isolatedResult(nil, reply); got["type"] != "error" {
			t.Errorf("result(%+v) = %v", reply, got)
		}
	}

	frame := map[string]any{"message": map[string]any{"content": []any{map[string]any{"type": "text", "text": "a"}}}}
	if assistantFrameText(frame) != "a" {
		t.Error("frame text is lost")
	}
}
