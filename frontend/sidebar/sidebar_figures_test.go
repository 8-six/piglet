package sidebar

import (
	"testing"
	"time"
)

func TestTokens(t *testing.T) {
	tests := map[int]string{950: "950", 1000: "1K", 24500: "24.5K", 3_000_000: "3M", 1_250_000: "1.2M"}
	for n, want := range tests {
		if got := tokens(n); got != want {
			t.Errorf("tokens(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestUntil(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	tests := []struct {
		name     string
		deadline int64
		want     string
	}{
		{"unknown", 0, ""},
		{"past", now.Unix() - 5, ""},
		{"minutes", now.Add(12 * time.Minute).Unix(), "12m"},
		{"hours", now.Add(4*time.Hour + 5*time.Minute).Unix(), "4h"},
		{"days", now.Add(5*24*time.Hour + time.Hour).Unix(), "5d"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := until(tt.deadline, now); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
