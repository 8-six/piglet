package convert

import "testing"

func TestToolResultToMcpContent_NeverEmpty(t *testing.T) {
	for _, content := range []any{nil, 3, []any{}, []any{text("")}} {
		got := ToolResultToMcpContent(map[string]any{"content": content})
		if len(got) != 1 || got[0]["type"] != "text" || got[0]["text"] != "" {
			t.Errorf("content %v = %v", content, got)
		}
	}

	got := ToolResultToMcpContent(map[string]any{"content": []any{text("a"), image()}})
	if len(got) != 2 || got[0]["text"] != "a" || got[1]["mimeType"] != "image/png" {
		t.Errorf("blocks = %v", got)
	}
}

func TestExtractAllToolResults_StopsAtTheAssistantTurn(t *testing.T) {
	messages := []map[string]any{
		{"role": "toolResult", "toolCallId": "old"},
		{"role": "assistant"},
		{"role": "toolResult", "toolCallId": "a", "content": "1"},
		{"role": "user", "content": "steer"},
		{"role": "toolResult", "toolCallId": "b", "content": "2", "isError": true},
	}

	results, stop := ExtractAllToolResults(messages)
	if stop != 1 || len(results) != 2 || results[0].ToolCallID != "a" || results[1].ToolCallID != "b" {
		t.Fatalf("results = %+v, stop %d", results, stop)
	}

	if results[0].IsError || !results[1].IsError {
		t.Errorf("error flags = %+v", results)
	}

	_, stop = ExtractAllToolResults(nil)
	if stop != -1 {
		t.Errorf("stop with no assistant = %d", stop)
	}
}
