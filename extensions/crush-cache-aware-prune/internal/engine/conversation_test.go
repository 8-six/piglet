package engine

import (
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-shared/value"
)

func TestIndexAndReplace(t *testing.T) {
	msgs := messages(400, "u", "c:a:read:f", "u", "c:b:grep:g:err")
	c := index(msgs)

	if c.Turns != 2 || len(c.Calls) != 2 || c.ByID["a"].Turn != 1 || c.ByID["b"].Turn != 2 || !c.ByID["b"].IsError {
		t.Fatalf("index: %+v", c)
	}

	if c.ByID["a"].Tokens != 100 {
		t.Errorf("tokens = %d, want 100", c.ByID["a"].Tokens)
	}

	out := replace(msgs, map[int]string{c.ByID["a"].Result: "gone"})
	if text := value.As[string](object(list(object(out[2])["content"])[0])["text"]); text != "gone" {
		t.Error("result not replaced")
	}

	if index(msgs).Tokens[2] != 100 {
		t.Error("the original message must not change")
	}
}

func TestStringArguments(t *testing.T) {
	msgs := []any{
		map[string]any{"role": "user", "content": "x"},
		map[string]any{"role": "assistant", "content": []any{
			map[string]any{"type": "toolCall", "id": "a", "name": "read", "arguments": `{"path":"f"}`},
		}},
	}

	if p := index(msgs).ByID["a"].path(); p != "f" {
		t.Errorf("path = %q", p)
	}
}
