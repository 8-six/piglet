package ccproto

import (
	"encoding/json"
	"testing"
)

func TestUserMessage_WireShape(t *testing.T) {
	got, err := json.Marshal(UserMessage{Content: "hi"})
	want := `{"type":"user","session_id":"","message":{"role":"user","content":"hi"},"parent_tool_use_id":null}`

	if err != nil || string(got) != want {
		t.Errorf("Marshal = %s, %v", got, err)
	}
}
