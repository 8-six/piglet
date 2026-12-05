package crush

import (
	"time"
)

const (
	maxSpeeds    = 16                     // recent tokens-per-second samples kept for the sparkline
	minSpeedTime = 200 * time.Millisecond // a shorter turn says nothing about speed
)

// statsFile is the live file's "stats" object (frontend/sidebar.Stats): output speed and cache figures. Speeds are the
// recent tokens-per-second samples, one per assistant message, oldest first; the token counts are the branch totals.
type statsFile struct {
	Speeds     []float64 `json:"speeds,omitempty"`
	Avg        float64   `json:"avg,omitempty"`
	Peak       float64   `json:"peak,omitempty"`
	Out        int       `json:"out,omitempty"`
	CacheRead  int       `json:"read,omitempty"`
	CacheWrite int       `json:"write,omitempty"`
	NewInput   int       `json:"new,omitempty"`
	EndedAt    int64     `json:"endedAt,omitempty"` // Unix seconds of the last assistant message's end
}

// speedLog collects one tokens-per-second sample per assistant message. The state's mutex guards it.
type speedLog struct {
	started time.Time
	samples []float64
	sum     float64
	count   int
	peak    float64
	ended   time.Time
}

func (l *speedLog) start(now time.Time) { l.started = now }

// end records a finished assistant message that produced output tokens.
func (l *speedLog) end(now time.Time, output int) {
	l.ended = now

	elapsed := now.Sub(l.started)
	if l.started.IsZero() || output <= 0 || elapsed < minSpeedTime {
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

// file is the stats object for the branch totals t, or nil when there is nothing to show.
func (l *speedLog) file(t totals) *statsFile {
	if l.count == 0 && t.Messages == 0 {
		return nil
	}

	f := &statsFile{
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

// roleAssistant is the role of the messages whose speed is measured.
const roleAssistant = "assistant"

type usageTokens struct {
	Output int `json:"output"`
}

type eventMessage struct {
	Role  string      `json:"role"`
	Usage usageTokens `json:"usage"`
}

// messageUsage reads the role and output tokens of a message_start or message_end event.
func messageUsage(data map[string]any) (role string, output int) {
	var event struct {
		Message eventMessage `json:"message"`
	}

	if !decode(data, &event) {
		return "", 0
	}

	return event.Message.Role, event.Message.Usage.Output
}

func (s *state) messageStarted(data map[string]any) {
	role, _ := messageUsage(data)
	if role != roleAssistant {
		return
	}

	s.mu.Lock()
	s.speed.start(time.Now())
	s.mu.Unlock()
}

func (s *state) messageEnded(data map[string]any) {
	role, output := messageUsage(data)
	if role != roleAssistant {
		return
	}

	s.mu.Lock()
	s.speed.end(time.Now(), output)
	s.mu.Unlock()
}
