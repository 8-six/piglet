package webbus

import (
	"encoding/json"
	"testing"
)

func TestAnswerKeepsTheWireNames(t *testing.T) {
	raw, err := json.Marshal(Answer{ToolCallID: "c1", Handled: true, Pending: true})
	if err != nil {
		t.Fatal(err)
	}

	if string(raw) != `{"toolCallId":"c1","handled":true,"pending":true}` {
		t.Errorf("Answer = %s", raw)
	}
}
