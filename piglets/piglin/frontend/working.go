package frontend

import (
	"regexp"
	"strings"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/format"
	"github.com/8-six/piglin/frontend/modelpicker"
	"github.com/8-six/piglin/frontend/style"
	"github.com/8-six/piglin/frontend/working"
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

// workingRow is the animated indicator row for the current frame, "" while PiG is idle.
func (s *session) workingRow() string {
	node, ok := workingNode(s.dock)
	if !ok {
		s.workingSince = time.Time{}

		return ""
	}

	if s.workingSince.IsZero() {
		s.workingSince = time.Now()
	}

	preset := s.live.cfg.Animation()
	spent := time.Since(s.workingSince)

	if spent < workingDelay && working.Animated(preset) { // the next frame draws it, if there is still work then
		return ""
	}

	label := s.live.cfg.Label()
	if node.Kind != fe.WorkingAgent {
		label = workingLabel(node.Message)
	}

	row := working.Frame(s.palette, preset, label, s.tick)

	after := boxChipSep + "esc to cancel"

	if spent >= elapsedAfter && working.Animated(preset) { // a still row would show an old time
		after = boxChipSep + format.Duration(spent) + after
	}

	return row + s.palette.Fg(style.TextSubtle, after)
}

const (
	workingDelay = 150 * time.Millisecond // work shorter than this shows no indicator
	elapsedAfter = 5 * time.Second
)

// workingLabel is PiG's message on one row, without its own words for the key that cancels.
func workingLabel(message string) string {
	label := strings.Join(strings.Fields(ansi.Strip(message)), " ")

	return strings.ReplaceAll(cancelHint.ReplaceAllString(label, ""), "...", style.Ellipsis)
}

var cancelHint = regexp.MustCompile(` ?\((?:escape|esc) to cancel\)`)

// syncAnimation starts the frame ticker for the working indicator or model picker.
func (s *session) syncAnimation() {
	if s.animating || s.closed || !s.needsAnimation() {
		return
	}

	s.animating = true

	go s.runAnimation()
}

func (s *session) needsAnimation() bool {
	return !s.suspended && (s.choose.open && s.choose.kind == modelpicker.PickModel ||
		isWorking(s.dock) && working.Animated(s.live.cfg.Animation()))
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

			if s.closed || !s.needsAnimation() {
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
