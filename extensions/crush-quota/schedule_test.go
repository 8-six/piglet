package crushquota

import (
	"testing"
	"time"
)

func TestScheduleFetchesOncePerInterval(t *testing.T) {
	var s Schedule

	now := time.Unix(1000, 0)

	if !s.Begin(now, time.Minute) {
		t.Fatal("the first fetch must start")
	}

	if s.Begin(now.Add(time.Hour), time.Minute) {
		t.Error("a second fetch started while one runs")
	}

	s.End()

	if s.Begin(now.Add(30*time.Second), time.Minute) {
		t.Error("fetched again inside the interval")
	}

	if !s.Begin(now.Add(2*time.Minute), time.Minute) {
		t.Error("no fetch after the interval")
	}

	s.End()
	s.Reset()

	if !s.Begin(now.Add(2*time.Minute), time.Minute) {
		t.Error("Reset must allow an immediate fetch")
	}
}

func TestInterval(t *testing.T) {
	tests := []struct {
		minutes int
		want    time.Duration
	}{
		{0, DefaultInterval}, {-3, DefaultInterval}, {1, time.Minute}, {15, 15 * time.Minute},
	}

	for _, tt := range tests {
		if got := Interval(tt.minutes); got != tt.want {
			t.Errorf("Interval(%d) = %v, want %v", tt.minutes, got, tt.want)
		}
	}
}
