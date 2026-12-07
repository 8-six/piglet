package quota

import (
	"testing"
	"time"
)

func TestWindowPercentClamps(t *testing.T) {
	tests := []struct {
		used float64
		want int
	}{{-5, 0}, {0, 0}, {12.4, 12}, {12.5, 13}, {99.9, 100}, {250, 100}}

	for _, tt := range tests {
		if got := (Window{Used: tt.used}).Percent(); got != tt.want {
			t.Errorf("Percent(%v) = %d, want %d", tt.used, got, tt.want)
		}
	}
}

func TestLeftAndCountdown(t *testing.T) {
	now := time.Unix(1_000_000, 0)

	if _, ok := (Window{}).Left(now); ok {
		t.Error("a window without a reset time has a countdown")
	}

	past, _ := Window{ResetsAt: 10}.Left(now)
	if past != 0 {
		t.Errorf("a past reset left %v, want 0", past)
	}

	tests := []struct {
		d            time.Duration
		short, count string
	}{
		{30 * time.Second, "", "now"},
		{12 * time.Minute, "12m", "12m"},
		{4*time.Hour + 17*time.Minute, "4h", "4h 17m"},
		{26 * time.Hour, "26h", "1d 2h"},
		{3*day + 5*time.Hour, "3d", "3d 5h"},
	}

	for _, tt := range tests {
		if got := Short(tt.d); got != tt.short {
			t.Errorf("Short(%v) = %q, want %q", tt.d, got, tt.short)
		}

		if got := Countdown(tt.d); got != tt.count {
			t.Errorf("Countdown(%v) = %q, want %q", tt.d, got, tt.count)
		}
	}
}

func TestElapsed(t *testing.T) {
	now := time.Unix(10_000, 0)

	tests := []struct {
		at   int64
		want string
	}{{0, ""}, {10_000 - 20, "just now"}, {10_000 - 300, "5m ago"}, {10_000 - 7300, "2h ago"}}

	for _, tt := range tests {
		if got := Elapsed(tt.at, now); got != tt.want {
			t.Errorf("Elapsed(%d) = %q, want %q", tt.at, got, tt.want)
		}
	}
}
