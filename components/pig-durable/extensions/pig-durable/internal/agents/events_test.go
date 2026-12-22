package agents

import (
	"slices"
	"testing"
)

func TestEvents_SessionLifeCycle(t *testing.T) {
	s := serve(t)
	s.Emit("session_start", map[string]any{})

	if _, ok := s.a.context(); !ok {
		t.Fatal("the session context was not kept")
	}

	s.Emit("tool_execution_start", map[string]any{})

	turn := func(prompt string) map[string]any {
		return map[string]any{"prompt": prompt, "systemPromptOptions": map[string]any{}}
	}
	got, _ := s.Emit("before_agent_start", turn("ask @explore")).(map[string]any)
	message, _ := got["message"].(map[string]any)

	if message["customType"] != MentionType {
		t.Errorf("before_agent_start = %v", got)
	}

	if s.Emit("before_agent_start", turn("plain")) != nil {
		t.Error("a plain prompt changed the turn")
	}

	s.Emit("session_shutdown", map[string]any{})

	if !s.a.gate.Closed() || !slices.Contains(s.Methods(), "getSessionID") {
		t.Errorf("calls = %v", s.Methods())
	}
}
