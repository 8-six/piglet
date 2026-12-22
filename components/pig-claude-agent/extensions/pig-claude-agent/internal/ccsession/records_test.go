package ccsession

import (
	"encoding/json"
	"testing"
)

func TestBlock_WireShapes(t *testing.T) {
	for want, block := range map[string]Block{
		`{"type":"tool_result","tool_use_id":"a","content":"c"}`: ToolResultBlock{
			Type: "tool_result", ToolUseID: "a", Content: "c",
		},
		`{"type":"image","source":{"type":"base64","media_type":"image/png","data":"x"}}`: ImageBlock{
			Type: "image", Source: ImageSource{Type: "base64", MediaType: "image/png", Data: "x"},
		},
		`{"b":1,"a":2}`: RawBlock(`{"b":1,"a":2}`),
	} {
		got, err := json.Marshal(block)
		if err != nil || string(got) != want {
			t.Errorf("Marshal(%#v) = %s, %v", block, got, err)
		}
	}
}
