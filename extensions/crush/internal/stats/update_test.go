package stats

import "testing"

func TestUpdateOfReadsTheDeltaAndTheProvidersCount(t *testing.T) {
	data := map[string]any{
		"message": map[string]any{
			"role": "assistant", "usage": map[string]any{"output": float64(7), "cacheRead": 5},
		},
		"assistantMessageEvent": map[string]any{"type": "text_delta", "delta": "héllo"},
	}

	chars, counted, ok := Update(data)
	if !ok || chars != 5 || counted.Output != 7 || counted.CacheRead != 5 {
		t.Errorf("Update = %d %+v %v", chars, counted, ok)
	}

	data["message"] = map[string]any{"role": "user"}

	if _, _, ok := Update(data); ok {
		t.Error("a user message counted as streamed output")
	}

	if _, _, ok := Update(map[string]any{}); ok {
		t.Error("an empty event counted")
	}
}

func TestUpdateTellsAnAbsentCountFromAZeroOne(t *testing.T) {
	zero := map[string]any{"message": map[string]any{
		"role": "assistant", "usage": map[string]any{"output": 0, "input": nil},
	}}

	_, counted, _ := Update(zero)
	if !counted.HasOutput || counted.HasInput || counted.HasCacheRead {
		t.Errorf("counted = %+v, want only the output present", counted)
	}
}
