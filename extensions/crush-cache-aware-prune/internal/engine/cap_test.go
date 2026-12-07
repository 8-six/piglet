package engine

import "testing"

func TestCapLifecycle(t *testing.T) {
	s := NewState()
	n := 400000

	start, ok := s.BeginCap(&n, 500000, func() bool { return true })
	if !ok || start.Tokens != n || start.Limit != 350000 {
		t.Fatalf("unexpected cap: %+v %v", start, ok)
	}

	if _, ok := s.BeginCap(&n, 500000, func() bool { return true }); ok {
		t.Fatal("overlapping cap accepted")
	}

	s.EndCap()

	if _, ok := s.BeginCap(&n, 500000, func() bool { return true }); !ok {
		t.Fatal("cap did not reset")
	}

	if CompactionAllowed(map[string]any{"compaction": map[string]any{"enabled": false}}, "p", "m") {
		t.Fatal("disabled compaction allowed")
	}
}
