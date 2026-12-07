package ccsession

import (
	"encoding/json"
	"testing"
)

// The field order is the order Claude Code's library writes, which a prompt-cache match depends on.
func TestRecordsMarshalInTheOrderTheLibraryWrites(t *testing.T) {
	base := Base{
		UUID: "u", SessionID: "s", Timestamp: "t", Cwd: "/w", UserType: "external", Version: "1", Entrypoint: "sdk-cli",
	}

	tests := []struct {
		name string
		in   any
		want string
	}{
		{
			"user",
			UserRecord{Type: "user", Base: base, Message: Message{Role: "user", Content: "hi"}},
			`{"type":"user","uuid":"u","parentUuid":null,"sessionId":"s","timestamp":"t","isSidechain":false,"cwd":"/w",` +
				`"userType":"external","version":"1","gitBranch":"","slug":"","entrypoint":"sdk-cli","message":{"role":"user",` +
				`"content":"hi"}}`,
		},
		{
			"attachment",
			AttachmentRecord{Type: "attachment", Attachment: map[string]any{"k": 1}, Base: Base{UUID: "u"}},
			`{"type":"attachment","attachment":{"k":1},"uuid":"u","parentUuid":null,"sessionId":"","timestamp":"",` +
				`"isSidechain":false,"cwd":"","userType":"","version":"","gitBranch":"","slug":"","entrypoint":""}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := json.Marshal(tt.in)
			if err != nil || string(got) != tt.want {
				t.Errorf("got %s, %v\nwant %s", got, err, tt.want)
			}
		})
	}
}

func TestBlocksNameTheirTypeAndRawBlocksKeepTheirBytes(t *testing.T) {
	for want, block := range map[string]Block{
		"text": TextBlock{}, "thinking": ThinkingBlock{}, "tool_use": ToolUseBlock{}, "tool_result": ToolResultBlock{},
		"image": ImageBlock{},
	} {
		if got := block.blockType(); got != want {
			t.Errorf("%T type = %q, want %q", block, got, want)
		}
	}

	raw := RawBlock(`{"type":"tool_result",  "tool_use_id":"t","content":"x"}`)

	got, err := json.Marshal(raw)
	if err != nil || string(got) != `{"type":"tool_result","tool_use_id":"t","content":"x"}` {
		t.Errorf("raw = %s, %v", got, err)
	}

	if raw.blockType() != "tool_result" {
		t.Errorf("raw block type = %q", raw.blockType())
	}
}
