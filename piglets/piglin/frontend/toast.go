package frontend

import (
	"slices"
	"strings"
	"time"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/chat"
	"github.com/8-six/piglin/frontend/states"
	"github.com/8-six/piglin/frontend/style"
)

// toast is a notice in the top right corner, which never takes the keys.
type toast struct {
	text  string
	level fe.ToastLevel
	timer *time.Timer // takes it away; nil for an error, which stays until a key
}

const (
	maxToasts     = 3 // the newest ones
	toastRows     = 4 // of text
	minToastWidth = 36
	maxToastWidth = 48
	toastFrame    = 4 // the bar and the padding
)

// showLevelToast shows a notice for as long as its level needs. One with the same text takes its place.
func (s *session) showLevelToast(text string, level fe.ToastLevel) {
	s.dropToasts(func(t *toast) bool { return t.text == text })

	notice := &toast{text: text, level: level}
	s.toasts = append(s.toasts, notice)

	for len(s.toasts) > maxToasts {
		oldest := s.toasts[0]
		s.dropToasts(func(t *toast) bool { return t == oldest })
	}

	life := s.live.cfg.ToastLife()

	switch level { //nolint:exhaustive // an info toast stays as long as the setting says
	case fe.ToastError:
		return
	case fe.ToastWarning:
		life *= 2
	default:
	}

	notice.timer = time.AfterFunc(life, func() {
		s.mu.Lock()
		defer s.mu.Unlock()

		if !s.closed && s.dropToasts(func(t *toast) bool { return t == notice }) {
			_ = s.paint() // a failed repaint is retried by the next one
		}
	})
}

// dropToasts takes the notices away that match, and reports whether there were any.
func (s *session) dropToasts(match func(*toast) bool) bool {
	had := len(s.toasts)
	s.toasts = slices.DeleteFunc(s.toasts, func(t *toast) bool {
		if !match(t) {
			return false
		}

		if t.timer != nil {
			t.timer.Stop()
		}

		return true
	})

	return len(s.toasts) < had
}

// readToasts takes the errors away once the user pressed a key, as they had the time to read them.
func (s *session) readToasts() {
	if s.dropToasts(func(t *toast) bool { return t.level == fe.ToastError }) {
		_ = s.paint() // a failed repaint is retried by the next one
	}
}

// putToasts draws the notices over everything, the newest on top.
func (s *session) putToasts(grid [][]segment) {
	const margin = 2

	y := 1

	for _, notice := range slices.Backward(s.toasts) {
		rows := s.toastRows(notice, s.columns-2*margin)
		x := s.columns - margin - ansi.StringWidth(rows[0])

		for _, row := range rows {
			if y < len(grid) {
				grid[y] = cover(grid[y], x, row, s.columns)
			}

			y++
		}

		y++ // a row between two of them
	}
}

// toastRows are the rows of a notice, as wide as its text needs.
func (s *session) toastRows(notice *toast, room int) []string {
	p := s.raised
	glyph, token := states.ToastMark(toastKind(notice.text, notice.level))
	text := glyph + " " + notice.text
	width := min(max(ansi.StringWidth(text)+toastFrame, minToastWidth), maxToastWidth, room)

	lines := strings.Split(ansi.Wrap(text, width-toastFrame, ""), "\n")
	if len(lines) > toastRows {
		lines = lines[:toastRows]
		lines[toastRows-1] = ansi.Truncate(lines[toastRows-1], width-toastFrame-1, "") + style.Ellipsis
	}

	rows := make([]string, len(lines))

	for i, line := range lines {
		if rest, first := strings.CutPrefix(line, glyph); first && i == 0 {
			line = p.Bold(token, glyph) + p.Fg(style.Text, rest)
		} else {
			line = p.Fg(style.Text, line)
		}

		rows[i] = p.Panel(style.Overlay, p.Fg(token, icon.Cursor.String())+" "+line, width)
	}

	return rows
}

// toastKind maps PiG's levels to the marks of a notice. A notice that nothing was there confirms nothing.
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

// modelNotice starts PiG's notice of a model switch. The status row names the model already.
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
