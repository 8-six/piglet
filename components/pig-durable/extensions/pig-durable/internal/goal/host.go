package goal

import (
	"time"
)

// host is what the goal state machine needs from PiG, so tests can drive turns with a fake host.
type host interface {
	now() time.Time
	branch() ([]map[string]any, error)
	appendEntry(state State) error
	sendUser(content, deliverAs string) error
	idle() bool
	widget(state State)
	notify(message string)
	settings() settings
}
