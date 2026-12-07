package providers

import (
	"testing"
	"time"
)

func TestWindowLabel(t *testing.T) {
	tests := []struct {
		seconds int64
		want    string
	}{
		{0, "Primary"},
		{18000, "5h"},
		{604800, "Weekly"},
		{259200, "3d"},
		{3600, "1h"},
		{900, "15m"},
		{86400, "24h"},
		{5400, "90m"},
		{606600, "10110m"},
		{65, "65s"},
		{1, "1s"},
	}

	for _, tt := range tests {
		if got := WindowLabel(tt.seconds, "Primary"); got != tt.want {
			t.Errorf("WindowLabel(%d) = %q, want %q", tt.seconds, got, tt.want)
		}
	}
}

func TestResetAtAndPercent(t *testing.T) {
	now := time.Unix(1000, 0)

	if got := ResetAt(5000, 10, now); got != 5000 {
		t.Errorf("absolute time ignored: %d", got)
	}

	if got := ResetAt(0, 60, now); got != 1060 {
		t.Errorf("relative time = %d, want 1060", got)
	}

	if got := ResetAt(0, 0, now); got != 0 {
		t.Errorf("unknown reset = %d", got)
	}

	if Percent(-1) != 0 || Percent(140) != 100 || Percent(33.5) != 33.5 {
		t.Error("Percent does not clamp to 0..100")
	}
}

func TestUsedPercent(t *testing.T) {
	tests := []struct {
		name        string
		used, limit float64
		want        float64
	}{
		{"half", 5, 10, 50},
		{"over", 15, 10, 100},
		{"no limit", 5, 0, 0},
		{"negative", -1, 10, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := UsedPercent(tt.used, tt.limit); got != tt.want {
				t.Errorf("UsedPercent(%v, %v) = %v, want %v", tt.used, tt.limit, got, tt.want)
			}
		})
	}
}
