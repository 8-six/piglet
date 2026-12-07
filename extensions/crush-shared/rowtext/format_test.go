package rowtext

import (
	"testing"
	"time"
)

func TestCount(t *testing.T) {
	tests := map[int]string{0: "0", 950: "950", 1000: "1.0K", 12_400: "12.4K", 1_200_000: "1.2M"}

	for n, want := range tests {
		if got := Count(n); got != want {
			t.Errorf("Count(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestUntil(t *testing.T) {
	now := time.Unix(1_000_000, 0)

	tests := []struct {
		seconds int64
		want    string
	}{
		{-5, "now"}, {0, "now"}, {30, "1m"}, {90 * 60, "1h"}, {4 * 3600, "4h"}, {5 * 86400, "5d"},
	}

	for _, tt := range tests {
		if got := Until(now, now.Unix()+tt.seconds); got != tt.want {
			t.Errorf("Until(+%ds) = %q, want %q", tt.seconds, got, tt.want)
		}
	}
}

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

func TestPlural(t *testing.T) {
	if got := Plural(1, "tool"); got != "1 tool" {
		t.Errorf("Plural(1) = %q", got)
	}

	if got := Plural(0, "tool"); got != "0 tools" {
		t.Errorf("Plural(0) = %q", got)
	}

	if got := Plural(3, "server"); got != "3 servers" {
		t.Errorf("Plural(3) = %q", got)
	}
}
