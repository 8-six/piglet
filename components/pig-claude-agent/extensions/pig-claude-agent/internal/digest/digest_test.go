package digest

import (
	"testing"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/convert"
)

func sum(t *testing.T, m map[string]any) string {
	t.Helper()

	d, err := Message(m)
	if err != nil {
		t.Fatal(err)
	}

	return d
}

func text(s string) map[string]any { return map[string]any{"type": "text", "text": s} }

func TestMessage_IgnoresMetadata(t *testing.T) {
	a := map[string]any{"role": "user", "content": []any{text("hi")}}
	b := map[string]any{"role": "user", "content": []map[string]any{text("hi")}, "timestamp": 5.0}

	if sum(t, a) != sum(t, b) {
		t.Error("metadata or slice type changed the digest")
	}
}

func TestMessage_ChangesWithVisibleContent(t *testing.T) {
	call := func(args map[string]any) map[string]any {
		return map[string]any{"role": "assistant", "content": []any{
			map[string]any{"type": "toolCall", "id": "1", "name": "bash", "arguments": args},
		}}
	}
	result := func(isError bool, content ...any) map[string]any {
		return map[string]any{"role": "toolResult", "toolCallId": "1", "isError": isError, "content": content}
	}
	image := map[string]any{"type": "image", "data": "aGk=", "mimeType": "image/png"}

	messages := []map[string]any{
		{"role": "user", "content": "hi"},
		{"role": "user", "content": "ho"},
		{"role": "user", "content": []any{text("hi")}},
		{"role": "user", "content": []any{image}},
		{"role": "user", "content": []any{}},
		{"role": "assistant", "content": []any{text("hi")}},
		call(map[string]any{"cmd": "ls"}),
		call(map[string]any{"cmd": "rm"}),
		result(false, text("ok")),
		result(true, text("ok")),
		result(false, text("ok"), image),
	}
	seen := map[string]int{}

	for i, m := range messages {
		d := sum(t, m)
		if j, ok := seen[d]; ok {
			t.Errorf("messages %d and %d share a digest", j, i)
		}

		seen[d] = i
	}
}

func TestMessage_ThinkingCountsOnlyWhenReplayable(t *testing.T) {
	msg := func(provider, thought string) map[string]any {
		return map[string]any{"role": "assistant", "provider": provider, "content": []any{
			text("a"), map[string]any{"type": "thinking", "thinking": thought, "thinkingSignature": "sig"},
		}}
	}

	if sum(t, msg("other", "x")) != sum(t, msg("other", "y")) {
		t.Error("another provider's thinking changed the digest")
	}

	if sum(t, msg(convert.ProviderID, "x")) == sum(t, msg(convert.ProviderID, "y")) {
		t.Error("replayable thinking was ignored")
	}
}

func TestMessage_RejectsOtherRoles(t *testing.T) {
	_, err := Message(map[string]any{"role": "system"})
	if err == nil {
		t.Error("system message was digested")
	}

	_, err = Messages([]map[string]any{{"role": "user", "content": "a"}, {}})
	if err == nil {
		t.Error("Messages accepted a message with no role")
	}
}

func TestMessages_OneDigestEach(t *testing.T) {
	m := map[string]any{"role": "user", "content": "a"}

	got, err := Messages([]map[string]any{m, m})
	if err != nil || len(got) != 2 || got[0] != got[1] || len(got[0]) != 64 {
		t.Errorf("Messages = %v, %v", got, err)
	}
}
