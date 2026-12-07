package frontend

import (
	"testing"
	"time"

	"github.com/8-six/pig-crush/frontend/quota"
)

func TestClockRunsOnlyWhileTheChipCountsResets(t *testing.T) {
	off := false
	usable := &quota.Data{Provider: "p", Windows: []quota.Window{{Label: "5h", Used: 20}}}

	tests := []struct {
		name   string
		quota  *quota.Data
		resets *bool
		closed bool
		want   bool
	}{
		{name: "chip with resets", quota: usable, want: true},
		{name: "no quota", want: false},
		{name: "resets off", quota: usable, resets: &off, want: false},
		{name: "closed", quota: usable, closed: true, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var s session

			s.live.state.Quota = tt.quota
			s.live.cfg.QuotaChipResets = tt.resets
			s.closed = tt.closed

			if got := s.countsTime(); got != tt.want {
				t.Errorf("countsTime = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestClockEndsWithTheSession(t *testing.T) {
	s := session{animDone: make(chan struct{})}
	beat := make(chan time.Time)
	done := make(chan struct{})

	go func() {
		s.runClock(beat)
		close(done)
	}()

	beat <- time.Now()

	close(s.animDone)

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("the clock kept running after the session closed")
	}
}
