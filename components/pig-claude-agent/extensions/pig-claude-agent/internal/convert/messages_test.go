package convert

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/ccsession"
)

func call(id string) map[string]any {
	return map[string]any{"type": "toolCall", "id": id, "name": "bash"}
}

func TestPiMessages_GroupsResultsAfterTheirAssistantTurn(t *testing.T) {
	out, ids, origins, err := PiMessages([]map[string]any{
		{"role": "user", "content": ""},
		{"role": "assistant", "content": []any{call("a.1"), call("b")}},
		{"role": "toolResult", "toolCallId": "a.1", "content": "one"},
		{"role": "user", "content": "steer"},
		{"role": "toolResult", "toolCallId": "b", "content": "two"},
		{"role": "system"},
	}, nil, map[string]json.RawMessage{"b": json.RawMessage(`{"recorded":true}`)})
	if err != nil {
		t.Fatal(err)
	}

	if want := [][]int{{0}, {1}, {2, 4}, {3}}; !reflect.DeepEqual(origins, want) {
		t.Fatalf("origins = %v", origins)
	}

	if ids["a.1"] != "a_1" || out[0].Content != "[empty]" {
		t.Errorf("ids = %v, first = %v", ids, out[0])
	}

	results, ok := out[2].Content.([]ccsession.Block)
	if !ok || len(results) != 2 {
		t.Fatalf("results = %#v", out[2].Content)
	}

	first, ok := results[0].(ccsession.ToolResultBlock)
	if !ok || first.ToolUseID != "a_1" || first.Content != "one" {
		t.Errorf("first result = %#v", results[0])
	}

	if _, ok = results[1].(ccsession.RawBlock); !ok {
		t.Errorf("recorded result = %#v", results[1])
	}
}

func TestPiMessages_AssistantContent(t *testing.T) {
	thinking := map[string]any{"type": "thinking", "thinking": "t", "thinkingSignature": "s"}

	out, _, _, err := PiMessages([]map[string]any{
		{"role": "assistant", "content": []any{}},
		{"role": "assistant", "provider": "other", "content": []any{thinking}},
		{"role": "assistant", "provider": ProviderID, "content": []map[string]any{thinking, text("x")}},
	}, nil, nil)
	if err != nil || len(out) != 2 {
		t.Fatalf("out = %v, %v", out, err)
	}

	omitted, _ := out[0].Content.([]ccsession.Block)
	kept, _ := out[1].Content.([]ccsession.Block)

	if len(omitted) != 1 || omitted[0] != (ccsession.TextBlock{Type: "text", Text: "[incompatible content omitted]"}) {
		t.Errorf("foreign thinking = %#v", omitted)
	}

	if len(kept) != 2 {
		t.Errorf("own thinking = %#v", kept)
	}
}

func TestPiMessages_UserImages(t *testing.T) {
	out, _, _, err := PiMessages([]map[string]any{
		{"role": "user", "content": []any{image()}},
		{"role": "user", "content": []any{}},
		{"role": "user"},
	}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	blocks, ok := out[0].Content.([]ccsession.Block)
	if !ok || len(blocks) != 1 || out[1].Content != "[image]" || out[2].Content != "[empty]" {
		t.Errorf("out = %v", out)
	}
}
