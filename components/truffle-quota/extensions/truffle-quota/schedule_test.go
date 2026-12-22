package trufflequota

import (
	"testing"
	"time"
)

func TestSchedule_FetchesOncePerInterval(t *testing.T) {
	t.Parallel()

	var s Schedule

	now := time.Unix(1000, 0)
	if !s.Begin(now, time.Minute) || s.Begin(now.Add(time.Hour), time.Minute) {
		t.Fatal("never two at once")
	}

	s.End()

	if s.Begin(now.Add(time.Second), time.Minute) {
		t.Error("too soon")
	}

	s.Reset()

	if !s.Begin(now.Add(time.Second), time.Minute) {
		t.Error("a reset starts over")
	}

	if Interval(0) != DefaultInterval || Interval(1) != MinInterval || Interval(9) != 9*time.Minute {
		t.Error("wrong interval")
	}
}
