// Package stats keeps the speed and cache figures of a session: tokens per second per assistant message and the
// prediction of the message being streamed, which the provider's own counts replace as they arrive.
package stats

import "time"

const (
	maxSpeeds = 16 // recent tokens-per-second samples kept for the sparkline

	// MinSpeedTime is the shortest turn that says anything about speed.
	MinSpeedTime = 200 * time.Millisecond
)

// File is the live file's "stats" object (frontend/sidebar.Stats): output speed and cache figures. Speeds are the
// recent tokens-per-second samples, one per assistant message, oldest first; the token counts are the branch totals.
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

// SpeedLog collects one tokens-per-second sample per assistant message. The zero value is ready to use; the caller
// serializes access.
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

// End records a finished assistant message that produced output tokens. A message that took less than [MinSpeedTime] or
// produced nothing adds no sample, though it still marks the end time.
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
