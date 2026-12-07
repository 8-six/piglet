package crushwebtools

import (
	"encoding/json"
	"testing"
)

func TestAnswerRoundTripsThroughJSON(t *testing.T) {
	want := Answer{ToolCallID: "c1", Handled: true, Pending: true, Text: "t", IsError: true}

	raw, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}

	if got := decodeAnswer(json.RawMessage(raw)); got != want {
		t.Errorf("decoded %+v, want %+v", got, want)
	}

	var generic map[string]any
	if json.Unmarshal(raw, &generic) != nil || decodeAnswer(generic) != want {
		t.Errorf("a map payload decodes differently: %v", generic)
	}
}
