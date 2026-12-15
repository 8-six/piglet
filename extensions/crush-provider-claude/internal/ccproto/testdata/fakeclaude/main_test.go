package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"testing"
)

func TestRespondWritesOneControlResponseLine(t *testing.T) {
	var buf bytes.Buffer

	out = bufio.NewWriter(&buf)

	respond("r1", map[string]any{"ok": true})

	var got struct {
		Type     string `json:"type"`
		Response struct {
			Subtype   string `json:"subtype"`
			RequestID string `json:"request_id"`
		} `json:"response"`
	}

	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &got); err != nil {
		t.Fatalf("output %q is not one JSON line: %v", buf.String(), err)
	}

	if got.Type != "control_response" || got.Response.Subtype != "success" || got.Response.RequestID != "r1" {
		t.Fatalf("response = %+v", got)
	}
}
