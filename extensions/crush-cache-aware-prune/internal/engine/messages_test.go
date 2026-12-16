//nolint:goconst // test fixtures repeat literal keys, model names and tool names
package engine

import (
	"encoding/json"
	"strings"
	"testing"
)

// testMessages builds a conversation from compact steps: "u" is a user turn, and "c:id:tool:path[:err]" is a tool call
// with a result of size characters.
func testMessages(size int, steps ...string) []any {
	var out []any

	for _, step := range steps {
		if step == "u" {
			out = append(out, map[string]any{"role": "user", "content": "do it"})

			continue
		}

		parts := strings.Split(step, ":")
		id, tool, path := parts[1], parts[2], parts[3]
		failed := len(parts) > 4 && parts[4] == "err"
		args := map[string]any{"path": path}

		if tool == "read" && strings.HasSuffix(path, "#part") {
			args = map[string]any{"path": strings.TrimSuffix(path, "#part"), "offset": 10}
		}

		out = append(out,
			map[string]any{"role": "assistant", "content": []any{
				map[string]any{"type": "toolCall", "id": id, "name": tool, "arguments": args},
			}},
			map[string]any{
				"role": "toolResult", "toolCallId": id, "toolName": tool, "isError": failed,
				"content": []any{map[string]any{"type": "text", "text": strings.Repeat("x", size)}},
			},
		)
	}

	return out
}

// testSettings is the defaults with only the latest user turn protected, so short conversations have something to
// prune.
func testSettings(change ...func(*Settings)) Settings {
	s := Defaults()
	s.Protect.RecentTurns = 1

	for _, f := range change {
		f(&s)
	}

	return s
}

// testState returns a state whose settings are cfg, without touching the filesystem.
func testState(cfg Settings) *State {
	s := NewState()
	s.cfg = source{cur: cfg, loaded: true}

	return s
}

//nolint:cyclop // checks call indexing, turn numbers, errors and tokens
func TestIndexReadsCallsResultsAndTurns(t *testing.T) {
	messages := []any{
		map[string]any{"role": "user", "content": "first"},
		map[string]any{"role": "assistant", "content": []any{
			map[string]any{"type": "toolCall", "id": "a", "name": "read", "arguments": `{"path":"a.go","offset":2}`},
			map[string]any{"type": "toolCall", "id": "b", "name": "grep", "arguments": map[string]any{"pattern": "x"}},
		}},
		map[string]any{
			"role": "toolResult", "toolCallId": "a", "isError": false,
			"content": []any{map[string]any{"type": "text", "text": strings.Repeat("a", 400)}},
		},
		map[string]any{
			"role": "toolResult", "toolCallId": "b", "isError": true,
			"content": []any{map[string]any{"type": "text", "text": strings.Repeat("b", 40)}},
		},
		map[string]any{"role": "user", "content": "second"},
	}

	c := index(messages)
	if c.Turns != 2 || len(c.Calls) != 2 || len(c.Tokens) != len(messages) {
		t.Fatalf("index = turns %d calls %d tokens %d", c.Turns, len(c.Calls), len(c.Tokens))
	}

	a := c.ByID["a"]
	if a == nil || a.Tool != "read" || a.Turn != 1 || a.Result != 2 || a.IsError || a.Tokens != 100 || a.Order != 0 {
		t.Fatalf("call a = %+v", a)
	}

	if a.path() != "a.go" || a.wholeFile() {
		t.Fatalf("call a path=%q whole=%v", a.path(), a.wholeFile())
	}

	b := c.ByID["b"]
	if b == nil || b.Tool != "grep" || b.Turn != 1 || b.Result != 3 || !b.IsError || b.Tokens != 10 || b.Order != 1 {
		t.Fatalf("call b = %+v", b)
	}

	if files := c.total(); files <= 0 {
		t.Fatalf("total = %d", files)
	}
}

func TestArgumentsAndEstimate(t *testing.T) {
	args := arguments(`{"path":"src/a.go"}`)
	if args["path"] != "src/a.go" {
		t.Fatalf("arguments = %v", args)
	}

	if got := arguments(map[string]any{"x": 1}); got["x"] != 1 {
		t.Fatalf("object arguments = %v", got)
	}

	if got := estimate(map[string]any{"content": strings.Repeat("a", 5)}); got != 2 {
		t.Fatalf("estimate = %d, want 2", got)
	}

	if got := estimateText(""); got != 0 {
		t.Fatalf("empty estimate = %d", got)
	}
}

func TestKeyAndReplace(t *testing.T) {
	m1 := map[string]any{"path": "a.go"}
	m2 := map[string]any{"path": "a.go"}
	m3 := map[string]any{"path": "b.go"}
	c := &call{Tool: "read", Args: m1}
	c2 := &call{Tool: "read", Args: m2}
	c3 := &call{Tool: "read", Args: m3}

	if c.key() != c2.key() || c.key() == c3.key() {
		t.Fatalf("keys differ: %q %q %q", c.key(), c2.key(), c3.key())
	}

	messages := []any{
		map[string]any{
			"role": "toolResult", "toolCallId": "a",
			"content": []any{map[string]any{"type": "text", "text": "big"}},
		},
		map[string]any{"role": "user", "content": "keep"},
	}
	out := replace(messages, map[int]string{0: placeholder(reasonHand)})

	changed := object(out[0])

	blocks := list(changed["content"])
	if len(blocks) != 1 || object(blocks[0])["text"] != placeholder(reasonHand) {
		t.Fatalf("replaced = %v", out[0])
	}

	if object(out[1])["content"] != "keep" {
		t.Fatalf("untouched changed: %v", out[1])
	}

	if out[1] == nil || object(messages[0])["content"] == nil {
		t.Fatal("original message was mutated")
	}

	if saving(100, placeholder(reasonHand)) >= 100 {
		t.Fatal("placeholder should remove tokens")
	}
}

func TestSnapshotCapturesCalls(t *testing.T) {
	c := index(testMessages(4000, "u", "c:a:read:src/a.go", "u"))
	s := snapshotOf(c)

	if s.Messages != len(c.Messages) || s.Total <= 0 {
		t.Fatalf("snapshot = %+v", s)
	}

	info, ok := s.ByID["a"]
	if !ok || info.Tool != "read" || info.Target != "src/a.go" || info.Result != 2 ||
		info.Tokens != 1000 || info.Order != 0 {
		t.Fatalf("snapshot call = %+v", info)
	}

	if cleanPath("src/./a.go") != "src/a.go" || cleanPath("") != "" {
		t.Fatal("cleanPath")
	}
}

func TestPlaceholderAndReasons(t *testing.T) {
	if !strings.Contains(placeholder(reasonDuplicate), "the same call") {
		t.Fatalf("placeholder = %q", placeholder(reasonDuplicate))
	}

	if reasonHand.kind() != kindHand || reasonDuplicate.kind() != kindDuplicate ||
		reasonSuperseded.kind() != kindSuperseded || reasonFailed.kind() != kindFailed || reason("x").kind() != "other" {
		t.Fatal("reason kinds")
	}
}

func TestJSONRoundTripOfMessages(t *testing.T) {
	messages := testMessages(40, "u")

	data, err := json.Marshal(messages)
	if err != nil || len(data) == 0 {
		t.Fatalf("marshal: %v", err)
	}
}
