package crush

import (
	"time"

	"github.com/8-six/pig-crush/extensions/crush/internal/stats"
)

// liveCheck is how long the liveUsage setting is trusted before the file is read again.
const liveCheck = 2 * time.Second

// eventMessage is the part of a message_start or message_end event the speed log reads.
type eventMessage struct {
	Role  string      `json:"role"`
	Usage usageTokens `json:"usage"`
}

type usageTokens struct {
	Output int `json:"output"`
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

// messageStarted starts the speed and stream logs for an assistant message.
func (s *state) messageStarted(data map[string]any) {
	role, _ := messageUsage(data)
	if role != stats.RoleAssistant {
		return
	}

	s.mu.Lock()
	now := time.Now()
	s.speed.Start(now)
	s.stream.Begin(now)
	s.mu.Unlock()
}

// messageEnded records the speed of a finished assistant message and stops the stream prediction.
func (s *state) messageEnded(data map[string]any) {
	role, output := messageUsage(data)
	if role != stats.RoleAssistant {
		return
	}

	s.mu.Lock()
	s.speed.End(time.Now(), output)
	s.stream.End()
	s.mu.Unlock()
}

// messageUpdated adds a streamed delta and, at most every stats.StreamEvery, rewrites the live file with the figures so
// far. It rewrites only the streaming object of the last file built, so no host call is made per token. settings is the
// path of the settings file, which can turn live usage off.
func (s *state) messageUpdated(data map[string]any, settings string) {
	chars, counted, ok := stats.Update(data)
	if !ok {
		return
	}

	now := time.Now()

	s.mu.Lock()
	if !s.liveUsageOn(now, settings) {
		s.mu.Unlock()

		return
	}

	due := s.stream.Add(now, chars, counted)
	live, path := s.last, s.path
	live.Streaming = s.stream.File(now)

	if due && path != "" {
		_ = s.publish(path, live) // the live file is best effort; the next change rewrites it
	}
	s.mu.Unlock()
}

// liveUsageOn reports whether the liveUsage setting is on, reading the file at most every liveCheck. The caller holds
// mu.
func (s *state) liveUsageOn(now time.Time, settings string) bool {
	if now.Sub(s.liveChecked) >= liveCheck {
		s.liveChecked = now
		off := readSettings(settings).LiveUsage
		s.liveOff = off != nil && !*off
	}

	return !s.liveOff
}
