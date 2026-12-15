package frontend

import (
	"strings"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/working"
)

// workingNode is the indicator PiG mounted in the dock while something runs.
func workingNode(dock nodes) (fe.Working, bool) {
	for _, e := range dock {
		if w, ok := e.node.(fe.Working); ok {
			return w, true
		}
	}

	return fe.Working{}, false
}

// workingRow is the animated indicator row for the current frame, "" while PiG is idle. It stands where Crush draws its
// own: the bottom of the chat, under the last message. The agent's turn uses the label from the settings; other work
// (compaction, retry) keeps PiG's message.
func (s *session) workingRow() string {
	node, ok := workingNode(s.dock)
	if !ok {
		return ""
	}

	label := s.live.cfg.Label()
	if node.Kind != fe.WorkingAgent {
		label = strings.Join(strings.Fields(ansi.Strip(node.Message)), " ")
	}

	return working.Frame(s.palette, s.live.cfg.Animation(), label, s.tick)
}

// syncAnimation starts the frame ticker while PiG works with an animated preset. The ticker stops itself on the first
// tick that finds the dock idle or the preset still, so nothing runs while idle. The caller holds the lock.
func (s *session) syncAnimation() {
	if s.animating || s.closed || !isWorking(s.dock) || !working.Animated(s.live.cfg.Animation()) {
		return
	}

	s.animating = true

	go s.runAnimation()
}

func (s *session) runAnimation() {
	ticker := time.NewTicker(working.Interval)
	defer ticker.Stop()

	for {
		select {
		case <-s.animDone:
			return
		case <-ticker.C:
			s.mu.Lock()

			if s.closed || !isWorking(s.dock) || !working.Animated(s.live.cfg.Animation()) {
				s.animating = false
				s.mu.Unlock()

				return
			}

			s.tick++
			_ = s.paint() // a failed repaint is retried by the next one
			s.mu.Unlock()
		}
	}
}
