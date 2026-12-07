package checkpoints

import (
	"testing"
	"time"
)

func TestSize(t *testing.T) {
	tests := map[int64]string{0: "0 B", 1023: "1023 B", 1536: "1.5 KiB", 3 << 20: "3.0 MiB"}

	for n, want := range tests {
		if got := Size(n); got != want {
			t.Errorf("Size(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestAge(t *testing.T) {
	now := time.UnixMilli(10_000_000_000)
	at := func(ago time.Duration) int64 { return now.Add(-ago).UnixMilli() }

	tests := []struct {
		name string
		ms   int64
		want string
	}{
		{"unknown", 0, ""},
		{"a moment", at(3 * time.Second), "now"},
		{"seconds", at(42 * time.Second), "42s"},
		{"minutes", at(3*time.Minute + 20*time.Second), "3m"},
		{"hours", at(5 * time.Hour), "5h"},
		{"days", at(72 * time.Hour), "3d"},
		{"future", at(-time.Hour), "now"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Age(tt.ms, now); got != tt.want {
				t.Errorf("Age = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPluralAndClock(t *testing.T) {
	if Plural(1, "file") != "1 file" || Plural(0, "file") != "0 files" || Plural(2, "checkpoint") != "2 checkpoints" {
		t.Error("Plural")
	}

	if Clock(0) != "" {
		t.Error("an unknown time has no clock")
	}

	ms := time.Date(2026, 12, 6, 14, 3, 9, 0, time.UnixMilli(0).Location()).UnixMilli()
	if got := Clock(ms); got != "2026-12-06 14:03:09" {
		t.Errorf("Clock = %q", got)
	}
}
