package ccproto

import (
	"encoding/json"
	"testing"
)

func TestUserMessageWireShape(t *testing.T) {
	tests := []struct {
		name string
		in   UserMessage
		want string
	}{
		{
			"text",
			UserMessage{Content: "hi"},
			`{"type":"user","session_id":"","message":{"role":"user","content":"hi"},"parent_tool_use_id":null}`,
		},
		{
			"with priority and uuid",
			UserMessage{Content: []any{map[string]any{"type": "text", "text": "x"}}, Priority: "now", UUID: "u1"},
			`{"type":"user","session_id":"","message":{"role":"user","content":[{"text":"x","type":"text"}]},` +
				`"parent_tool_use_id":null,"priority":"now","uuid":"u1"}`,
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
