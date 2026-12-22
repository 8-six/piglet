package trufflecore

import (
	"time"

	"github.com/8-six/truffle/extensions/truffle-core/internal/stats"
)

// liveCheck is how long the liveUsage setting is trusted before the file is read again.
const liveCheck = 2 * time.Second

// eventMessage is the part of a message_start or message_end event the stream log reads.
type eventMessage struct {
	Role string `json:"role"`
}

// messageRole reads the role of the message of a message_start or message_end event.
func messageRole(data map[string]any) string {
	var event struct {
		Message eventMessage `json:"message"`
	}

	if !decode(data, &event) {
		return ""
	}

	return event.Message.Role
}

// messageStarted starts the stream log for an assistant message.
func (s *state) messageStarted(data map[string]any) {
	if messageRole(data) != stats.RoleAssistant {
		return
	}

	s.mu.Lock()
	s.stream.Begin()
	s.mu.Unlock()
}

// messageEnded stops the stream prediction of a finished assistant message.
func (s *state) messageEnded(data map[string]any) {
	if messageRole(data) != stats.RoleAssistant {
		return
	}

	s.mu.Lock()
	s.stream.End()
	s.mu.Unlock()
}

// messageUpdated adds a streamed delta and, at most every stats.StreamEvery, rewrites the live file with the figures so
// far.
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
	live.Streaming = s.stream.File()

	if due && path != "" {
		_ = s.publish(path, live) // the live file is best effort; the next change rewrites it
	}
	s.mu.Unlock()
}

// liveUsageOn reports whether the liveUsage setting is on, reading the file at most every liveCheck.
func (s *state) liveUsageOn(now time.Time, settings string) bool {
	if now.Sub(s.liveChecked) >= liveCheck {
		s.liveChecked = now
		off := readSettings(settings).LiveUsage
		s.liveOff = off != nil && !*off
	}

	return !s.liveOff
}
