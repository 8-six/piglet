package stats

import (
	"testing"
	"time"
)

func TestStreamLog_PrefersTheProvidersCount(t *testing.T) {
	t.Parallel()

	var log StreamLog

	now := time.Now()
	if !log.Add(now, 40, DeltaUsage{}) || log.Add(now, 4, DeltaUsage{}) {
		t.Fatal("writes come at most every StreamEvery")
	}

	if got := log.File(); got == nil || got.Out != 11 || !got.Guess {
		t.Fatalf("file = %+v", got)
	}

	log.Add(now, 0, DeltaUsage{Output: 7, HasOutput: true})

	if got := log.File(); got.Out != 7 || got.Guess {
		t.Errorf("file = %+v", got)
	}

	log.End()

	if log.File() != nil {
		t.Error("an ended log streams nothing")
	}
}
