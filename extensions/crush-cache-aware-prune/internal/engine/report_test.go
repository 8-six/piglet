package engine

import (
	"testing"
	"time"
)

func TestCacheState(t *testing.T) {
	p := resolve(Model{Provider: "anthropic", ID: "claude-sonnet-4-6"}, 0)
	now := time.Now()

	tests := []struct {
		name        string
		at          time.Time
		invalidated bool
		want        string
	}{
		{"no response yet", time.Time{}, false, "unknown"},
		{"recent response", now.Add(-time.Minute), false, "warm"},
		{"past the TTL", now.Add(-time.Hour), false, "cold"},
		{"invalidated wins", now.Add(-time.Minute), true, "invalidated"},
	}

	for _, tt := range tests {
		got, _ := cacheState(p, tt.at, tt.invalidated)
		if got != tt.want {
			t.Errorf("%s: state = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestShort(t *testing.T) {
	if Short(850) != "850" || Short(12_345) != "12.3k" {
		t.Errorf("short = %s %s", Short(850), Short(12_345))
	}
}

func TestReportChangesAndFigures(t *testing.T) {
	s := NewState()
	if !s.Changed([]byte("first")) || s.Changed([]byte("first")) || !s.Changed([]byte("second")) {
		t.Fatal("report change detection did not track the last body")
	}

	s.Forget()

	if !s.Changed([]byte("second")) {
		t.Fatal("forget did not force republication")
	}

	used := 175000

	f := s.Figures(500000, &used)
	if !f.Enabled || !f.CapEnabled || !f.CapActive || f.MaxTokens != 350000 || f.Used != used || f.Percent != 50 {
		t.Fatalf("unexpected figures: %+v", f)
	}
}
