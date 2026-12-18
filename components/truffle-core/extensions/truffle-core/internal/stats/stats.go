// Package stats keeps the token figures of a session: the branch totals and the prediction of the message being
// streamed, which the provider's own counts replace as they arrive.
package stats

import (
	"time"
)

// Totals are the tokens the branch's assistant messages reported.
type Totals struct {
	Input, Output, CacheRead, CacheWrite, Messages int
}

const (
	// StreamEvery is the least time between two live-file writes while streaming.
	StreamEvery = 250 * time.Millisecond

	// CharsPerToken is the rough size of a token, which turns streamed characters into a predicted token count.
	CharsPerToken = 4

	// RoleAssistant is the role of the messages whose stream is predicted.
	RoleAssistant = "assistant"
)

// StreamingFile is the live file's "streaming" object (frontend/livefile.Streaming): the output tokens of the
// assistant message being written, a prediction while Guess is set.
type StreamingFile struct {
	Out   int  `json:"out"`
	Guess bool `json:"guess,omitempty"`
}

// DeltaUsage is the output the provider has counted so far, from the partial message of an update.
type DeltaUsage struct {
	Output    int
	HasOutput bool
}

// StreamLog follows the message being streamed. The zero value is ready to use; the caller serializes access.
type StreamLog struct {
	active    bool
	chars     int
	counted   DeltaUsage
	lastWrite time.Time
}

// Begin starts following a new message, forgetting the previous one.
func (l *StreamLog) Begin() {
	*l = StreamLog{active: true}
}

// End stops following the message; [StreamLog.File] gives nothing until the next one starts.
func (l *StreamLog) End() { l.active, l.chars, l.counted = false, 0, DeltaUsage{} }

// Add records a delta of chars characters and what the provider counted, starting a message when none is followed.
func (l *StreamLog) Add(now time.Time, chars int, counted DeltaUsage) bool {
	if !l.active {
		l.Begin()
	}

	l.chars += chars
	if counted.HasOutput || counted.Output != 0 {
		l.counted.Output, l.counted.HasOutput = counted.Output, true
	}

	if now.Sub(l.lastWrite) < StreamEvery {
		return false
	}

	l.lastWrite = now

	return true
}

// File is the streaming object, nil when no message streams or nothing has arrived.
func (l *StreamLog) File() *StreamingFile {
	if !l.active || l.chars == 0 && !l.counted.HasOutput {
		return nil
	}

	f := &StreamingFile{Out: l.chars / CharsPerToken, Guess: true}

	if l.counted.HasOutput {
		f.Out, f.Guess = l.counted.Output, false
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
