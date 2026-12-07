package chat

import (
	"strings"
	"testing"
	"time"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
)

func TestFormatDuration(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want string
	}{
		{0, "0s"},
		{3 * time.Second, "3s"},
		{65 * time.Second, "1m 5s"},
		{2*time.Hour + 3*time.Minute, "2h 3m"},
	}

	for _, tt := range tests {
		if got := formatDuration(tt.d); got != tt.want {
			t.Errorf("formatDuration(%v) = %q, want %q", tt.d, got, tt.want)
		}
	}
}

func TestTurnFigures(t *testing.T) {
	tests := []struct {
		name  string
		usage fe.TurnUsage
		want  string
	}{
		{
			"everything",
			fe.TurnUsage{Input: 3900, Output: 275, CacheRead: 52_000, Duration: 12 * time.Second},
			"in 12s · 22.9 tok/s · in 3.9k · out 275 · cache 93%",
		},
		{"only the time", fe.TurnUsage{Duration: 0}, "in 0s"},
		{"too short for a speed", fe.TurnUsage{Output: 5, Duration: 50 * time.Millisecond}, "in 0s · out 5"},
		{"no cache read", fe.TurnUsage{Input: 100, Duration: time.Second}, "in 1s · in 100 · cache 0%"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := strings.Join(turnFigures(&tt.usage), " · "); got != tt.want {
				t.Errorf("figures = %q, want %q", got, tt.want)
			}
		})
	}
}
