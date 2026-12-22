package bridge

import "testing"

func TestFreshRun_ResolvePromptContinuesARewrittenTurn(t *testing.T) {
	b := New(Deps{AgentDir: t.TempDir()})
	tail := []map[string]any{{"role": "toolResult"}}

	for _, tt := range []struct {
		unparked, rewritten bool
		want                string
	}{
		{false, true, continueAfterRewritePrompt},
		{true, false, continueAfterResumePrompt},
		{false, false, ""},
	} {
		r := &freshRun{streamCall: &streamCall{messages: tail}, b: b, unparkedToolResult: tt.unparked}

		err := r.resolvePrompt(tt.rewritten)
		if err != nil || r.promptText != tt.want {
			t.Errorf("prompt = %q, %v; want %q", r.promptText, err, tt.want)
		}
	}
}
