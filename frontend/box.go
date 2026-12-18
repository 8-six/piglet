package frontend

// The composer in a box: the work counts on its top border, the mode and the model on its bottom one, and the work
// card in the composer's place while it is open.

import (
	"strings"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/layout"
	"github.com/8-six/truffle/frontend/livefile"
	"github.com/8-six/truffle/frontend/style"
)

// The to-do statuses and the footer values the frontend compares against.
const (
	todoCompleted  = "completed"
	todoInProgress = "in_progress"
	todoDone       = "done"
	thinkingOff    = "off"
	modelUnknown   = "unknown"
)

// boxGeo is where the box puts the composer and the work card inside geo.Editor.
type boxGeo struct {
	composer layout.Rect
	area     layout.Rect // the editor area minus the gap above it
	frame    bool        // false while a docked dialog has the editor's place
	card     []string    // the work card the box shows in the composer's place
}

// boxWidth is the width the composer's text gets inside a chat column width cells wide.
func boxWidth(width int) int { return max(0, width-4) } //nolint:mnd // "│ " and " │"

// boxExtra is how many rows the box adds to the editor area for a composer of rows lines: the gap above, the two
// borders and, while it is open, the part of the work card taller than the composer.
func (s *session) boxExtra(foot fe.Footer, chatW, rows int, docked bool) int { //nolint:revive // docked or floating
	if docked {
		return 0
	}

	extra := 3
	if s.workOpen {
		extra += max(0, len(s.workCard(foot, boxWidth(chatW)))+1-rows) // a blank row above the bottom border
	}

	return extra
}

// boxGeometry places the composer inside the box.
func (s *session) boxGeometry(geo layout.Geometry, foot fe.Footer, docked bool) (layout.Geometry, boxGeo) { //nolint:revive,lll // docked or floating
	geo = boxChat(geo)

	if docked {
		return geo, boxGeo{composer: geo.Editor, area: geo.Editor} // the docked dialog's box, for the row under it
	}

	e := geo.Editor
	e = layout.Rect{X: e.X, Y: e.Y + 1, W: e.W, H: e.H - 1}
	v := boxGeo{area: e, frame: true}
	v.composer = layout.Rect{X: e.X + 2, Y: e.Y + 1, W: e.W - 4, H: e.H - 2} //nolint:mnd // "│ " and the borders

	// A job's time counts from when it first shows, card open or not.
	s.bgJobs(foot, time.Now())

	if s.workOpen {
		v.card = s.workCard(foot, v.composer.W-1) // right-aligned figures end under the border's labels
	}

	return geo, v
}

// putBox draws the box's borders: the work counts on the top border, the mode and the model on the bottom one.
func (s *session) putBox(v boxGeo, foot fe.Footer, put func(layout.Rect, []string, bool)) {
	if !v.frame { // a docked dialog has the editor's place
		return
	}

	p := s.palette
	e := v.area
	title := s.boxTitle(foot)

	chips := workChips(s.live.view(), foot, false)
	if ansi.StringWidth(workChipText(chips)) > (e.W-6)/2 { //nolint:mnd // half the border, past the corners
		chips = workChips(s.live.view(), foot, true)
	}

	counts := s.workCounts(chips, e)
	put(layout.Rect{X: e.X, Y: e.Y, W: e.W, H: 1}, []string{boxBorder(p, e.W, "╭", "╮", "", counts)}, false)
	s.sides(e.Y+1, e.Bottom()-1, e, put)
	put(layout.Rect{X: e.X, Y: e.Bottom() - 1, W: e.W, H: 1},
		[]string{boxBorder(p, e.W, "╰", "╯", title.mode, title.model)}, false)
	s.hotBoxModel(foot, title.model, e, e.Bottom()-1)
}

type boxTitles struct{ mode, counts, model string }

// boxTitle is the box's labels: the mode and the model on the bottom border, and the long form of what runs, which
// the waiting question and the docked dialogs put on their top border.
func (s *session) boxTitle(foot fe.Footer) boxTitles {
	p := s.palette
	live := s.live.view()

	var t boxTitles

	t.mode = p.Fg(style.TextMuted, "mode ") + p.Fg(style.Accent, livefile.Mode(live))
	t.counts = workTitle(live, foot)
	t.model = s.boxModel(foot)

	return t
}

// boxBorder is "╭─ left ──────── right ─╮", the same plain line on every border. An empty label takes no room, so the
// right label ends three cells before the corner either way.
func boxBorder(p style.Palette, width int, open, end, left, right string) string {
	edge := func(text string) string { return p.Fg(style.Separator, text) }
	room := max(0, width-4) //nolint:mnd // the corner and a dash at each end

	if right != "" {
		right = " " + ansi.Truncate(right, max(0, room*2/3-2), style.Ellipsis) + " " //nolint:mnd // two thirds at most
	}

	if left != "" {
		left = " " + ansi.Truncate(left, max(0, room-ansi.StringWidth(right)-2), style.Ellipsis) + " " //nolint:mnd // spaces
	}

	fill := max(0, room-ansi.StringWidth(left)-ansi.StringWidth(right))

	return edge(open+"─") + left + edge(strings.Repeat("─", fill)) + right + edge("─"+end)
}

// todoWidget reports whether PiG's lines are the to-do widget over the composer, which the box's work card replaces.
func todoWidget(lines []string) bool {
	for _, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(ansi.Strip(line)), "To-Do") {
			return true
		}
	}

	return false
}
