package frontend

import (
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

// heldCommand is a slash command that waits for PiG to take input again.
type heldCommand struct {
	text  string
	until time.Time
}

// holdLife is how long a held command waits.
const holdLife = 3 * time.Second

// sendCommand submits a slash command to PiG. The report screen of the command that opened our overlay has the input
// until PiG closes it, so what the overlay sends waits for that. Otherwise it says why it cannot send.
func (s *session) sendCommand(text string) {
	switch {
	case s.takesCommands():
		s.env.Send(text)
	case s.reportOverlay != "" && s.env.Send != nil:
		s.held = heldCommand{text: text, until: time.Now().Add(holdLife)}
	default:
		s.refuseCommand()
	}
}

// dialogDelay lets PiG finish the key first: a dialog it opens while it handles a key gets no keys.
const dialogDelay = 20 * time.Millisecond

// takesCommands reports whether PiG takes a command now.
func (s *session) takesCommands() bool {
	ed, ok := editorNode(s.dock)

	return ok && ed.Sendable && s.env.Send != nil
}

// sendHeld submits the held command once PiG takes input.
func (s *session) sendHeld() {
	if s.held.text == "" {
		return
	}

	switch held := s.held; {
	case s.takesCommands():
		s.held = heldCommand{}
		s.env.Send(held.text)
	case time.Now().After(held.until):
		s.held = heldCommand{}
		s.refuseCommand()
	default:
	}
}

func (s *session) refuseCommand() {
	s.showLevelToast("Cannot do that now: PiG is not taking input", fe.ToastError)
}
