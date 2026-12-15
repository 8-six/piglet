package subagent

import "testing"

func TestCountReadsNumbers(t *testing.T) {
	for in, want := range map[any]int{float64(3): 3, 4: 4, int64(5): 5, "6": 0, nil: 0} {
		if got := count(in); got != want {
			t.Fatalf("count(%v) = %d, want %d", in, got, want)
		}
	}
}

func TestUsageOfReadsAnAssistantMessageEnd(t *testing.T) {
	event := map[string]any{"message": map[string]any{
		"role":  "assistant",
		"usage": map[string]any{"totalTokens": float64(100), "output": float64(20)},
	}}

	tokens, output := usageOf(event, 1, 5)
	if tokens != 100 || output != 25 {
		t.Fatalf("usageOf = %d, %d, want 100, 25", tokens, output)
	}

	tokens, output = usageOf(map[string]any{"message": map[string]any{"role": "user"}}, 1, 5)
	if tokens != 1 || output != 5 {
		t.Fatalf("usageOf of a user message = %d, %d, want 1, 5", tokens, output)
	}
}
