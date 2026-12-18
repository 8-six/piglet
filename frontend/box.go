package frontend

// Boxed composers for the mixed look, after the reference the user sent: TRUFFLE_STYLE=mix with TRUFFLE_LAYOUT=box
// (the work strip inside the box), boxc (a centred column, the strip above the box) or open (no sides, the prompt
// glyphs kept). A prototype, not part of the shipped frontend.

import (
	"time"

	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/editor"
	"github.com/8-six/truffle/frontend/layout"
	"github.com/8-six/truffle/frontend/sidebar"
	"github.com/8-six/truffle/frontend/style"
)

// centredMax is the widest the centred column grows.
const centredMax = 112

func init() { //nolint:gochecknoinits // prototype switch
	if layoutVariant == "box" || layoutVariant == "boxc" {
		editor.Bare = true
		editor.PromptWidth = 0
	}
}

// mixLayout reports whether a layout of the mixed look is on.
func mixLayout() bool {
	switch layoutVariant {
	case "mix", "box", "boxc", "open":
		return true
	default:
		return false
	}
}

// centre narrows r to at most centredMax cells around its middle.
func centre(r layout.Rect) layout.Rect {
	if r.W <= centredMax {
		return r
	}

	return layout.Rect{X: r.X + (r.W-centredMax)/2, Y: r.Y, W: centredMax, H: r.H} //nolint:mnd // half each side
}

// boxGeometry places the strip, the box or the rule, and the composer inside the editor area.
func (s *session) boxGeometry(geo layout.Geometry, foot fe.Footer) (layout.Geometry, variantGeo) {
	e := geo.Editor
	e = layout.Rect{X: e.X, Y: e.Y + 1, W: e.W, H: e.H - 1}

	if layoutVariant == "boxc" {
		geo.Chat = centre(geo.Chat)
		e = centre(e)
	}

	v := variantGeo{area: e, frame: true}

	switch layoutVariant {
	case "box":
		v.composer = layout.Rect{X: e.X + 2, Y: e.Y + 1, W: e.W - 4, H: e.H - 2} //nolint:mnd // "│ " and the borders
		s.bgJobs(foot, time.Now())                                               // a job's time counts from when it first shows, card open or not
		if s.workOpen {
			v.card = s.workCard(foot, v.composer.W-1) // right-aligned figures end under the border's labels
		}
	case "boxc":
		v.activity = s.mixStrip(foot, e.W-2) //nolint:mnd // lined up with the box's text
		top := e.Y + len(v.activity) + 1
		v.composer = layout.Rect{X: e.X + 2, Y: top, W: e.W - 4, H: e.Bottom() - 1 - top} //nolint:mnd // "│ "
	default: // open
		v.activity = s.mixStrip(foot, e.W)
		top := e.Y + len(v.activity) + 1
		v.composer = layout.Rect{X: e.X, Y: top, W: e.W, H: e.Bottom() - top}
	}

	return geo, v
}

// putBox draws the strip, then the box's borders or the open layout's rule.
func (s *session) putBox(v variantGeo, foot fe.Footer, put func(layout.Rect, []string, bool)) {

	if !v.frame { // a docked dialog has the editor's place
		return
	}

	p := s.palette
	e := v.area
	c := v.composer
	n := len(v.activity)
	edge := func(text string) string { return p.Fg(style.Separator, text) }

	title := s.boxTitle(foot)

	switch layoutVariant {
	case "box":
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
	case "boxc":
		if n > 0 {
			put(layout.Rect{X: e.X + 2, Y: e.Y, W: e.W - 2, H: n}, v.activity, false) //nolint:mnd // under the box's text
		}

		top := e.Y + n
		put(layout.Rect{X: e.X, Y: top, W: e.W, H: 1}, []string{boxBorder(p, e.W, "╭", "╮", title.left, title.right)}, false)

		for y := top + 1; y < e.Bottom()-1; y++ {
			put(layout.Rect{X: e.X, Y: y, W: 1, H: 1}, []string{edge("│")}, false)
			put(layout.Rect{X: e.Right() - 1, Y: y, W: 1, H: 1}, []string{edge("│")}, false)
		}

		put(layout.Rect{X: e.X, Y: e.Bottom() - 1, W: e.W, H: 1},
			[]string{boxBorder(p, e.W, "╰", "╯", title.mode, "")}, false)
	default: // open
		if n > 0 {
			put(layout.Rect{X: e.X, Y: e.Y, W: e.W, H: n}, v.activity, false)
		}

		right := title.right
		if title.mode != "" {
			right = title.mode + p.Fg(style.FgMoreSubtle, " • ") + right
		}

		put(layout.Rect{X: e.X, Y: c.Y - 1, W: e.W, H: 1}, []string{boxBorder(p, e.W, "─", "─", title.left, right)}, false)
	}
}

type boxTitles struct{ left, right, mode, counts, model string }

// boxTitle is the box's labels: "TRUFFLE ╱╱╱" on the left of the top border, the folder and the context on its right,
// the mode and what runs on the bottom border.
func (s *session) boxTitle(foot fe.Footer) boxTitles {
	p := s.palette
	live := s.live.view()

	var t boxTitles

	t.left = p.Bold(style.Primary, "TRUFFLE")
	t.right = sidebar.Where(p, foot, live, 40) //nolint:mnd // a folder's share of the border

	if m := sidebar.Meter(p, foot, live, 0, false); m != "" {
		t.right += p.Fg(style.FgMoreSubtle, " • ") + m
	}

	t.mode = p.Fg(style.TextMuted, "mode ") + p.Fg(style.Accent, sidebar.Mode(live))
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
