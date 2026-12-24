package frontend

// The status row under the box.

import (
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/corestate"
	"github.com/8-six/piglin/frontend/editor"
	"github.com/8-six/piglin/frontend/layout"
)

const (
	statusGap = 2  // the least cells between the two ends of the row
	minWhere  = 10 // the room that the location keeps beside the work counts
)

// boxStatus is the row under the box: the location and the work counts, then the extensions' statuses and the context.
func (s *session) boxStatus(foot fe.Footer, e layout.Rect, active bool) string {
	p := s.palette
	live := s.live.view()
	start := e.X + boxInset
	end := e.Right() - boxInset
	room := max(0, end-start-statusGap)

	right := s.contextChips(p, foot, true)
	if ansi.StringWidth(chipText(right)) > room/2 { // the location keeps half
		right = s.contextChips(p, foot, false)
	}

	room -= ansi.StringWidth(chipText(right))
	counts := fitCounts(live, room-minWhere-ansi.StringWidth(boxChipSep))

	if len(counts) < len(workChips(live, chipsLeast)) { // the counts matter more than the location
		counts = fitCounts(live, room)
	}

	work := s.boxWork(p, counts)
	whereRoom := room - ansi.StringWidth(chipText(work))

	left := work
	if where := corestate.Where(p, foot, live, max(0, whereRoom)); where != "" && whereRoom >= minWhere {
		left = append([]boxChip{{text: where}}, work...)
	} else if len(left) > 0 {
		left[0].gap = ""
	}

	leftWidth := ansi.StringWidth(chipText(left))

	if s.live.cfg.ShowStatuses() {
		status := editor.StatusRow(p, room-leftWidth-ansi.StringWidth(boxChipSep), mixStatuses(foot.ExtensionStatuses))
		if status != "" {
			right = joinChips([]boxChip{{text: status}}, right)
		}
	}

	rightWidth := ansi.StringWidth(chipText(right))
	gap := strings.Repeat(" ", max(0, end-start-leftWidth-rightWidth))

	return strings.Repeat(" ", boxInset) + s.fitBoxChips(left, e.Y, start, start+leftWidth, false, active) + gap +
		s.fitBoxChips(right, e.Y, end-rightWidth, end, true, active)
}
