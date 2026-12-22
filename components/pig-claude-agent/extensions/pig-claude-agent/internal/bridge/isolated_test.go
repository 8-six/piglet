package bridge

import (
	"errors"
	"testing"
)

func TestIsolatedPrompt_SummaryNeedsOneUserMessage(t *testing.T) {
	two := []map[string]any{user("a"), user("b")}

	_, err := isolatedPrompt(two, map[string]any{})
	if !errors.Is(err, errSummaryMessages) {
		t.Errorf("two = %v", err)
	}

	_, err = isolatedPrompt([]map[string]any{user("")}, map[string]any{})
	if !errors.Is(err, errSummaryPrompt) {
		t.Errorf("empty = %v", err)
	}

	got, err := isolatedPrompt(two, map[string]any{"cacheRetention": "none"})
	if err != nil || got != "a\nb" {
		t.Errorf("one-off = %q, %v", got, err)
	}

	_, err = isolatedPrompt(nil, map[string]any{"cacheRetention": "none"})
	if !errors.Is(err, errOneOffPrompt) {
		t.Errorf("one-off empty = %v", err)
	}
}
