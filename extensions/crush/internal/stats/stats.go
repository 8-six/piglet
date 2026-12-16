// Package stats keeps the speed and cache figures of a session: tokens per second per assistant message and the
// prediction of the message being streamed, which the provider's own counts replace as they arrive.
package stats

import (
	"time"
)

const (
	maxSpeeds = 16 // recent tokens-per-second samples kept for the sparkline

	// MinSpeedTime is the shortest turn that says anything about speed.
	MinSpeedTime = 200 * time.Millisecond
)

// File is the live file's "stats" object (frontend/sidebar.Stats): output speed and cache figures.
type File struct {
	Speeds     []float64 `json:"speeds,omitempty"`
	Avg        float64   `json:"avg,omitempty"`
	Peak       float64   `json:"peak,omitempty"`
	Out        int       `json:"out,omitempty"`
	CacheRead  int       `json:"read,omitempty"`
	CacheWrite int       `json:"write,omitempty"`
	NewInput   int       `json:"new,omitempty"`
	EndedAt    int64     `json:"endedAt,omitempty"` // Unix seconds of the last assistant message's end
}

// Totals are the tokens the branch's assistant messages reported.
type Totals struct {
	Input, Output, CacheRead, CacheWrite, Messages int
}

// SpeedLog collects one tokens-per-second sample per assistant message.
type SpeedLog struct {
	started time.Time
	samples []float64
	sum     float64
	count   int
	peak    float64
	ended   time.Time
}

// Start marks the moment an assistant message began.
func (l *SpeedLog) Start(now time.Time) { l.started = now }

// End records a finished assistant message that produced output tokens.
func (l *SpeedLog) End(now time.Time, output int) {
	l.ended = now

	elapsed := now.Sub(l.started)
	if l.started.IsZero() || output <= 0 || elapsed < MinSpeedTime {
		return
	}

	rate := float64(output) / elapsed.Seconds()

	l.samples = append(l.samples, rate)
	if len(l.samples) > maxSpeeds {
		l.samples = l.samples[1:]
	}

	l.sum += rate
	l.count++
	l.peak = max(l.peak, rate)
}

// File is the stats object for the branch totals t, or nil when there is nothing to show.
func (l *SpeedLog) File(t Totals) *File {
	if l.count == 0 && t.Messages == 0 {
		return nil
	}

	f := &File{
		Speeds: append([]float64(nil), l.samples...), Peak: l.peak,
		Out: t.Output, CacheRead: t.CacheRead, CacheWrite: t.CacheWrite, NewInput: t.Input,
	}

	if l.count > 0 {
		f.Avg = l.sum / float64(l.count)
	}

	if !l.ended.IsZero() {
		f.EndedAt = l.ended.Unix()
	}

	return f
}

const (
	// StreamEvery is the least time between two live-file writes while streaming.
	StreamEvery = 250 * time.Millisecond

	// CharsPerToken is the rough size of a token, which turns streamed characters into a predicted token count.
	CharsPerToken = 4

	// RoleAssistant is the role of the messages whose speed is measured.
	RoleAssistant = "assistant"
)

// StreamingFile is the live file's "streaming" object (frontend/sidebar.Streaming): the assistant message being
// written. Out and Speed are a prediction while Guess is set.
type StreamingFile struct {
	Out       int     `json:"out"`
	Speed     float64 `json:"speed,omitempty"`
	Guess     bool    `json:"guess,omitempty"`
	CacheRead int     `json:"read,omitempty"`
	NewInput  int     `json:"new,omitempty"`
}

// DeltaUsage is what the provider has counted so far, from the partial message of an update.
type DeltaUsage struct {
	Output, Input, CacheRead          int
	HasOutput, HasInput, HasCacheRead bool
}

// StreamLog follows the message being streamed. The zero value is ready to use; the caller serializes access.
type StreamLog struct {
	active    bool
	started   time.Time
	chars     int
	counted   DeltaUsage
	lastWrite time.Time
}

// Begin starts following a new message at now, forgetting the previous one.
func (l *StreamLog) Begin(now time.Time) {
	*l = StreamLog{active: true, started: now}
}

// End stops following the message; [StreamLog.File] gives nothing until the next one starts.
func (l *StreamLog) End() { l.active, l.chars, l.counted = false, 0, DeltaUsage{} }

// Add records a delta of chars characters and what the provider counted, starting a message when none is followed.
func (l *StreamLog) Add(now time.Time, chars int, counted DeltaUsage) bool {
	if !l.active {
		l.Begin(now)
	}

	l.chars += chars
	if counted.HasOutput || counted.Output != 0 {
		l.counted.Output, l.counted.HasOutput = counted.Output, true
	}

	if counted.HasInput || counted.Input != 0 {
		l.counted.Input = counted.Input
	}

	if counted.HasCacheRead || counted.CacheRead != 0 {
		l.counted.CacheRead = counted.CacheRead
	}

	if now.Sub(l.lastWrite) < StreamEvery {
		return false
	}

	l.lastWrite = now

	return true
}

// File is the streaming object at now, nil when no message streams or nothing has arrived.
func (l *StreamLog) File(now time.Time) *StreamingFile {
	if !l.active || l.chars == 0 && !l.counted.HasOutput {
		return nil
	}

	f := &StreamingFile{
		Out: l.chars / CharsPerToken, Guess: true, CacheRead: l.counted.CacheRead, NewInput: l.counted.Input,
	}

	if l.counted.HasOutput {
		f.Out, f.Guess = l.counted.Output, false
	}

	if elapsed := now.Sub(l.started); elapsed >= MinSpeedTime {
		f.Speed = float64(f.Out) / elapsed.Seconds()
	}

	return f
}

// Update reads a message_update event: the characters its delta carries, and what the provider has counted in the
// partial message.
func Update(data map[string]any) (chars int, counted DeltaUsage, ok bool) {
	message, isMap := data["message"].(map[string]any)
	if !isMap {
		return 0, DeltaUsage{}, false
	}

	if role, isString := message["role"].(string); !isString || role != RoleAssistant {
		return 0, DeltaUsage{}, false
	}

	if event, isMap := data["assistantMessageEvent"].(map[string]any); isMap {
		if delta, isString := event["delta"].(string); isString {
			chars = len([]rune(delta))
		}
	}

	if usage, isMap := message["usage"].(map[string]any); isMap {
		v, present := usage["output"]
		counted.Output, counted.HasOutput = number(v), present && v != nil
		v, present = usage["input"]
		counted.Input, counted.HasInput = number(v), present && v != nil
		v, present = usage["cacheRead"]
		counted.CacheRead, counted.HasCacheRead = number(v), present && v != nil
	}

	return chars, counted, true
}

// number reads a JSON number of any Go numeric type, 0 for anything else.
func number(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	case int64:
		return int(n)
	default:
		return 0
	}
}
