package stats

import "time"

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

// DeltaUsage is what the provider has counted so far, from the partial message of an update. The Has fields tell a
// count of zero from a count the provider did not send.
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

// Add records a delta of chars characters and what the provider counted, starting a message when none is followed. A
// count the update lacks keeps the last one reported. It reports whether the live file is due, at most once per
// [StreamEvery].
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

// File is the streaming object at now, nil when no message streams or nothing has arrived. The provider's output count
// replaces the prediction (characters over [CharsPerToken]) as soon as it is not zero.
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
