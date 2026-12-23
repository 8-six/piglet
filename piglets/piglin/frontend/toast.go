package frontend

import (
	"strings"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/chat"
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

// toastKind maps PiG's levels to the notice badges. A notice that nothing was there confirms nothing.
func toastKind(text string, level fe.ToastLevel) string {
	switch level { //nolint:exhaustive // anything but warning or error is an info toast
	case fe.ToastWarning:
		return "warning"
	case fe.ToastError:
		return "error"
	default:
	}

	if strings.HasPrefix(text, "No") {
		return "note"
	}

	return "info"
}

// modelNotice starts PiG's notice of a model switch. The border names the model already.
const modelNotice = "Model: "

// surfaceNotice shows a notice of the transcript as a toast: one that only passes, or a warning while the
// chat is empty.
func (s *session) surfaceNotice(op fe.Op) {
	toast, ok := op.Node.(fe.Toast)
	if !ok || !chat.Passing(toast) && (toast.Source == "" || toast.Source == chat.HostSource) {
		return
	}

	text := noticeText(toast)

	warns := toast.Level != fe.ToastInfo && !s.chat.Started()
	if !chat.Passing(toast) && !warns || s.mouse.seenToasts[op.ID] == text {
		return
	}

	if strings.HasPrefix(text, modelNotice) {
		return
	}

	if s.mouse.seenToasts == nil {
		s.mouse.seenToasts = map[string]string{}
	}

	s.mouse.seenToasts[op.ID] = text

	if strings.HasPrefix(text, "Moved to the background: ") {
		text += " · alt+w"
	}

	s.showLevelToast(text, toast.Level)
}

// noticeText is the notice on one line.
func noticeText(toast fe.Toast) string {
	text := toast.Text
	if text == "" {
		text = ansi.Strip(strings.Join(toast.Lines, " "))
	}

	return strings.Join(strings.Fields(text), " ")
}
