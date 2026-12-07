package stats

import (
	"testing"
	"time"
)

func TestStreamPredictsThenTheProviderCorrects(t *testing.T) {
	var l StreamLog

	start := time.Unix(1000, 0)
	l.Begin(start)

	if l.File(start) != nil {
		t.Error("a message with nothing streamed has figures")
	}

	l.Add(start, 400, DeltaUsage{})

	got := l.File(start.Add(2 * time.Second))
	if got == nil || got.Out != 100 || !got.Guess || got.Speed != 50 {
		t.Fatalf("prediction = %+v, want 100 tokens at 50 tok/s, guessed", got)
	}

	l.Add(start.Add(time.Second), 0, DeltaUsage{Output: 120, Input: 30, CacheRead: 900})

	got = l.File(start.Add(2 * time.Second))
	if got.Out != 120 || got.Guess || got.Speed != 60 || got.CacheRead != 900 || got.NewInput != 30 {
		t.Errorf("corrected = %+v, want the provider's 120 tokens, not guessed", got)
	}

	l.End()

	if l.File(start.Add(3*time.Second)) != nil {
		t.Error("figures survive the end of the message")
	}
}

func TestStreamWritesAtMostEveryInterval(t *testing.T) {
	var l StreamLog

	now := time.Unix(1000, 0)
	l.Begin(now)

	if !l.Add(now, 4, DeltaUsage{}) {
		t.Error("the first delta should write")
	}

	if l.Add(now.Add(StreamEvery/2), 4, DeltaUsage{}) {
		t.Error("a second delta inside the interval wrote")
	}

	if !l.Add(now.Add(StreamEvery), 4, DeltaUsage{}) {
		t.Error("a delta after the interval should write")
	}
}

func TestStreamSpeedWaitsForAMeaningfulTime(t *testing.T) {
	var l StreamLog

	now := time.Unix(1000, 0)
	l.Begin(now)
	l.Add(now, 400, DeltaUsage{})

	if got := l.File(now.Add(MinSpeedTime / 2)); got.Speed != 0 {
		t.Errorf("speed %v after a moment, want none", got.Speed)
	}
}

func TestStreamKeepsReportedCountsUntilReplaced(t *testing.T) {
	var l StreamLog

	now := time.Now()

	for _, usage := range []map[string]any{{"output": 10, "input": 20, "cacheRead": 30}, nil, {"input": 0}} {
		data := map[string]any{"message": map[string]any{"role": "assistant", "usage": usage}}
		chars, counted, _ := Update(data)
		l.Add(now, chars, counted)
	}

	got := l.File(now)
	if got == nil || got.Out != 10 || got.Guess || got.NewInput != 0 || got.CacheRead != 30 {
		t.Fatalf("stream = %+v", got)
	}
}
