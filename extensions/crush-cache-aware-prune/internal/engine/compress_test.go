package engine

import (
	"strings"
	"testing"
)

func TestCompressRecordsSummary(t *testing.T) {
	s := NewState()
	entry, count, err := s.Compress(map[string]any{"tool_call_ids": []any{"a", "b"}, "summary": " useful "})

	if err != nil || count != 2 || !strings.Contains(entry.Calls["a"], "useful") ||
		!strings.Contains(entry.Calls["b"], "a") {
		t.Fatalf("unexpected compression: %+v %d %v", entry, count, err)
	}

	_, _, err = s.Compress(map[string]any{"summary": "x"})
	if err == nil {
		t.Fatal("missing IDs accepted")
	}
}
