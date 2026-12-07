package subagent_test

import (
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/subagent"
)

func TestParseRequest(t *testing.T) {
	r := subagent.ParseRequest(map[string]any{
		"prompt": "do it", "subagent_type": "explore", "model": "a/b", "thinking": "high",
		"run_in_background": false, "worktree": true,
	})

	if r.Prompt != "do it" || r.Mode != "explore" || r.Model != "a/b" || r.Thinking != "high" {
		t.Fatalf("%+v", r)
	}

	if r.Background == nil || *r.Background || r.Worktree == nil || !*r.Worktree {
		t.Fatalf("%+v", r)
	}

	if r := subagent.ParseRequest(map[string]any{"prompt": "x"}); r.Background != nil || r.Worktree != nil {
		t.Fatalf("unset flags should stay nil: %+v", r)
	}
}

func TestParseRequestRejectsWrongTypes(t *testing.T) {
	r := subagent.ParseRequest(map[string]any{"prompt": 42, "run_in_background": "true", "worktree": 1})
	if r.Prompt != "" || r.Background != nil || r.Worktree != nil {
		t.Fatalf("wrong types accepted: %+v", r)
	}
}
