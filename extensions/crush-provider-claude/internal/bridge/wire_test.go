package bridge

import (
	"encoding/json"
	"testing"
)

func TestWireNamesReadAClaudeCodeFrame(t *testing.T) {
	frame := []byte(`{"type":"assistant","message":{"model":"claude","content":[` +
		`{"type":"tool_use","name":"Read","input":{"file_path":"/a"}}]}}`)

	var decoded map[string]any

	err := json.Unmarshal(frame, &decoded)
	if err != nil {
		t.Fatal(err)
	}

	if decoded[keyType] != kindAssistant {
		t.Fatalf("type = %v, want %q", decoded[keyType], kindAssistant)
	}

	message, _ := decoded[keyMessage].(map[string]any)
	blocks, _ := message[keyContent].([]any)
	block, _ := blocks[0].(map[string]any)
	input, _ := block[keyInput].(map[string]any)

	if message[keyModel] != "claude" || block[keyType] != kindToolUse || block[keyName] != "Read" ||
		input[keyFilePath] != "/a" {
		t.Errorf("wire names did not reach the fields: %v", decoded)
	}
}

func TestRateLimitWindowNames(t *testing.T) {
	reply := []byte(`{"rate_limits":{"five_hour":{"utilization":5},"seven_day":{"utilization":7}}}`)

	var decoded map[string]map[string]map[string]float64

	err := json.Unmarshal(reply, &decoded)
	if err != nil {
		t.Fatal(err)
	}

	limits := decoded["rate_limits"]
	if limits[windowFiveHour]["utilization"] != 5 || limits[windowSevenDay]["utilization"] != 7 {
		t.Errorf("window names did not match the reply: %v", limits)
	}
}
