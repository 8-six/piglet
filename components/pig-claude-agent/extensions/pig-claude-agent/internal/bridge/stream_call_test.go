package bridge

import "testing"

func TestMessagesOf_AcceptsBothShapes(t *testing.T) {
	m := user("a")

	for _, in := range []any{[]map[string]any{m}, []any{m, 3}} {
		if got := messagesOf(map[string]any{"messages": in}); len(got) != 1 {
			t.Errorf("messagesOf(%T) = %v", in, got)
		}
	}

	if messagesOf(map[string]any{}) != nil || (&streamCall{}).lastRole() != "" {
		t.Error("an empty context has messages")
	}

	if got := nonSystem([]map[string]any{{"role": "system"}, m}); len(got) != 1 {
		t.Errorf("nonSystem = %v", got)
	}
}

func TestErrorStream_CarriesTheReason(t *testing.T) {
	model := map[string]any{"id": "m"}

	for want, got := range map[string]map[string]any{
		"error": errorStream(model, "x").Result(), "aborted": abortedStream(model).Result(),
	} {
		if got["stopReason"] != want || got["errorMessage"] == nil {
			t.Errorf("result = %v", got)
		}
	}
}
