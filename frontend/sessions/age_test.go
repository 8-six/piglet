package sessions

import (
	"testing"
	"time"
)

func TestAge(t *testing.T) {
	now := time.Unix(10_000_000, 0)

	tests := []struct {
		ago  time.Duration
		want string
	}{
		{10 * time.Second, "now"},
		{5 * time.Minute, "5m"},
		{3 * time.Hour, "3h"},
		{48 * time.Hour, "2d"},
		{13 * 24 * time.Hour, "13d"},
		{28 * 24 * time.Hour, "4w"},
	}

	for _, tt := range tests {
		if got := Age(now, now.Add(-tt.ago)); got != tt.want {
			t.Errorf("Age(%v) = %q, want %q", tt.ago, got, tt.want)
		}
	}
}
