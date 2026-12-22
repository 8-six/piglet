package convert

import (
	"slices"
	"testing"
)

func TestToBridgeContext_ReplaysSystemMessages(t *testing.T) {
	tool := func(name string) map[string]any { return map[string]any{"name": name} }
	in := map[string]any{"systemPrompt": "stale", "messages": []any{
		map[string]any{
			"role": "system", "timestamp": 1.0, "content": "base",
			"toolsAdded": []any{tool("a"), tool("b")},
			"sections":   map[string]any{"cwd": "CWD", "rules": "RULES", "mine": "MINE", "skills": "SKILLS"},
		},
		map[string]any{"role": "user", "content": "hi"},
		map[string]any{
			"role": "system", "toolsRemoved": []any{tool("a")}, "toolsAdded": []any{tool("c")},
			"sections": map[string]any{"skills": nil, "rules": "RULES2"},
		},
	}}

	out := ToBridgeContext(in)

	if want := "base\n\nRULES2\n\nCWD\n\nMINE"; out["systemPrompt"] != want {
		t.Errorf("prompt = %q", out["systemPrompt"])
	}

	tools, _ := out["tools"].([]any)

	names := make([]string, 0, len(tools))
	for _, t := range tools {
		names = append(names, toolName(t))
	}

	if !slices.Equal(names, []string{"b", "c"}) {
		t.Errorf("tools = %v", names)
	}

	messages, _ := out["messages"].([]map[string]any)
	if len(messages) != 1 || in["systemPrompt"] != "stale" {
		t.Errorf("messages = %v, input prompt %v", messages, in["systemPrompt"])
	}
}

func TestToBridgeContext_LeavesAPlainContext(t *testing.T) {
	in := map[string]any{"systemPrompt": "p", "messages": []any{map[string]any{"role": "user"}}}

	if got := ToBridgeContext(in); got["systemPrompt"] != "p" || len(got) != 2 {
		t.Errorf("context = %v", got)
	}
}

func TestOrderedMap_ResettingKeepsThePosition(t *testing.T) {
	m := newOrderedMap[int]()
	m.set("a", 1)
	m.set("b", 2)
	m.set("a", 3)
	m.delete("zz")

	if !slices.Equal(m.keys, []string{"a", "b"}) || m.values["a"] != 3 {
		t.Errorf("map = %v %v", m.keys, m.values)
	}
}
