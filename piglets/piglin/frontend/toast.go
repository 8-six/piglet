package frontend

import (
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

// showLevelToast puts a notice on the top border for toastLife.
func (s *session) showLevelToast(text string, level fe.ToastLevel) {
	if s.mouse.toastTimer != nil {
		s.mouse.toastTimer.Stop()
	}

	s.mouse.toast = text
	s.mouse.toastLevel = level
	s.mouse.toastSeq++
	seq := s.mouse.toastSeq

	s.mouse.toastTimer = time.AfterFunc(s.live.cfg.ToastLife(), func() {
		s.mu.Lock()
		defer s.mu.Unlock()

		if s.closed || s.mouse.toastSeq != seq {
			return
		}

		s.mouse.toast = ""
		_ = s.paint() // a failed repaint is retried by the next one
	})
}

// toastKind maps PiG's levels to the notice badges.
func toastKind(level fe.ToastLevel) string {
	switch level { //nolint:exhaustive // anything but warning or error is an info toast
	case fe.ToastWarning:
		return "warning"
	case fe.ToastError:
		return "error"
	default:
		return "info"
	}
}
