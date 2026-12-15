package frontend

import (
	"strings"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/layout"
	"github.com/8-six/pig-crush/frontend/style"
)

// showToast shows text as an info toast.
func (s *session) showToast(text string) {
	s.showLevelToast(text, fe.ToastInfo)
}

// showLevelToast puts text over the help row for toastLife with the badge of its level. There is one slot: a new toast
// replaces the one showing and restarts the clock.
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

// putToast draws the notice over the help row, as Crush's status bar does: a badge, then the message on a faint success
// fill.
func (s *session) putToast(grid [][]segment, geo layout.Geometry) {
	if s.mouse.toast == "" || geo.Status.H == 0 {
		return
	}

	row := geo.Status.Bottom() - 1
	if row < 0 || row >= len(grid) {
		return
	}

	label, bg, soft := " OKAY! ", style.Success, style.SuccessMostSubtle

	switch s.mouse.toastLevel { //nolint:exhaustive // anything but a warning or an error is the OKAY badge
	case fe.ToastWarning:
		label, bg, soft = " WARNING ", style.Warning, style.WarningSubtle
	case fe.ToastError:
		label, bg, soft = " ERROR ", style.Error, style.DestructiveSubtle
	default:
	}

	badge := s.palette.Fill(bg, style.OnPrimary, style.Strong(label))
	room := max(0, geo.Status.W-1-ansi.StringWidth(ansi.Strip(badge)))
	message := ansi.Truncate(" "+s.mouse.toast, room, style.Ellipsis)
	message += strings.Repeat(" ", max(0, room-ansi.StringWidth(message)))

	text := badge + s.palette.Bg(soft, s.palette.Fg(style.FgBase, message))
	grid[row] = cover(grid[row], geo.Status.X+1, text, s.columns)
}
