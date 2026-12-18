package frontend

// Prototype layouts without the sidebar, picked with TRUFFLE_LAYOUT=line|frame|dock, to compare before choosing one.
// Not part of the shipped frontend.

import (
	"os"
	"strings"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/editor"
	"github.com/8-six/truffle/frontend/layout"
	"github.com/8-six/truffle/frontend/sidebar"
	"github.com/8-six/truffle/frontend/style"
)

// The prototype layouts, the to-do statuses and the footer values the frontend compares against.
const (
	variantBox     = "box"
	variantBoxC    = "boxc"
	variantDock    = "dock"
	variantLine    = "line"
	variantOpen    = "open"
	variantFrame   = "frame"
	variantMix     = "mix"
	todoCompleted  = "completed"
	todoInProgress = "in_progress"
	todoDone       = "done"
	thinkingOff    = "off"
	modelUnknown   = "unknown"
)

// layoutVariant is the layout: "" (the sidebar), "box", "boxc", "open", "line", "frame", "dock" or "mix". The mixed
// look picks "box" unless TRUFFLE_LAYOUT names another, and TRUFFLE_LAYOUT=sidebar keeps the sidebar.
var layoutVariant = pickVariant() //nolint:gochecknoglobals // prototype switch

func pickVariant() string {
	v := os.Getenv("TRUFFLE_LAYOUT")
	if !style.Mix {
		return v
	}

	switch v {
	case "":
		return variantBox
	case "sidebar":
		return ""
	default:
		return v
	}
}

// piFrame is the frame variant in the Pi look: labelled rules above and below the composer, no side borders.
var piFrame = style.Pi && layoutVariant == variantFrame //nolint:gochecknoglobals // prototype switch

//nolint:gochecknoinits // prototype switch
func init() {
	if piFrame {
		editor.Rules = false
	}
}

const (
	activityRows = 6  // the most rows the activity list takes
	panelMax     = 46 // the widest the dock variant's panel grows
	panelMin     = 30
)

// variantGeo is where a variant puts the composer and its decorations inside geo.Editor.
type variantGeo struct {
	composer layout.Rect
	activity []string
	panel    layout.Rect
	area     layout.Rect // the editor area minus the gap above it
	frame    bool
	card     []string // the work card the box layout shows in the composer's place
}

// variantDockWidth is the width the composer gets inside a chat column width cells wide.
func variantDockWidth(width int) int {
	switch layoutVariant {
	case variantFrame:
		if piFrame {
			return width
		}

		return max(0, width-4) //nolint:mnd // "│ " and " │"
	case variantDock:
		return max(0, width-panelWidth(width)-3) //nolint:mnd // " │ " between composer and panel
	case variantBox:
		return max(0, width-4) //nolint:mnd // "│ " and " │"
	case variantBoxC:
		return max(0, min(width, centredMax)-4) //nolint:mnd // "│ " and " │"
	default:
		return width
	}
}

func panelWidth(width int) int { return max(panelMin, min(panelMax, width*2/5)) } //nolint:mnd // two fifths

// variantActivity is the activity list for a composer width cells wide.
func (s *session) variantActivity(width int) []string {
	return sidebar.Activity(s.palette, s.live.view(), time.Now(), width, activityRows)
}

// panelLines are the dock variant's panel rows.
func (s *session) panelLines(foot fe.Footer, width int) []string {
	live := s.live.view()
	p := s.palette

	mode := p.Fg(style.TextMuted, "Mode ") + p.Bold(style.Primary, sidebar.Mode(live))
	counts := []string{}

	if c := sidebar.RunningCount(live); c != "" {
		counts = append(counts, c)
	}

	if c := sidebar.TodoCount(live); c != "" {
		counts = append(counts, c)
	}

	lines := []string{sidebar.Pad(mode, p.Fg(style.FgMoreSubtle, strings.Join(counts, " · ")), width)}

	if m := sidebar.Meter(p, foot, live, max(4, width-22), false); m != "" { //nolint:mnd // room for the figures
		lines = append(lines, m)
	}

	lines = append(lines, p.Fg(style.TextMuted, chipText(sidebar.Figures(foot, live))))
	lines = append(lines, s.variantActivity(width)...)

	return lines
}

func chipText(chips []sidebar.Chip) string {
	parts := make([]string, 0, len(chips))

	for _, c := range chips {
		if c.Label != "" {
			parts = append(parts, c.Label+" "+c.Value)
		} else {
			parts = append(parts, c.Value)
		}
	}

	return strings.Join(parts, " · ")
}

// variantExtra is how many rows the variant adds to the editor area for a composer of rows lines.
//
//nolint:cyclop,revive // one branch per variant; docked or floating
func (s *session) variantExtra(foot fe.Footer, chatW, rows int, docked bool) int {
	if docked {
		return 0
	}

	inner := variantDockWidth(chatW)

	switch layoutVariant {
	case variantLine:
		if a := s.variantActivity(inner - 2); len(a) > 0 { //nolint:mnd // the indent
			return len(a) + 3 //nolint:mnd // a gap, the rule, the rows and a gap
		}
	case variantFrame:
		extra := 3
		if a := s.variantActivity(inner); len(a) > 0 {
			extra += len(a) + 1
		}

		return extra
	case variantDock:
		return max(0, len(s.panelLines(foot, panelWidth(chatW)))-rows) + 1 // a gap above
	case variantMix:
		return len(s.mixStrip(foot, inner)) + 3 //nolint:mnd // a gap and the two rules
	case variantBox:
		extra := 3
		if s.workOpen {
			extra += max(0, len(s.workCard(foot, inner))+1-rows) // a blank row above the bottom border
		}

		return extra
	case variantBoxC:
		return len(s.mixStrip(foot, inner+4)) + 3 //nolint:mnd // a gap and the two borders; the strip sits above
	case variantOpen:
		return len(s.mixStrip(foot, inner)) + 2 //nolint:mnd // a gap and the rule
	default:
	}

	return 0
}

// variantGeometry moves the chat to the top when the variant drops the header, and splits the editor area.
//
//nolint:cyclop,funlen,revive // one branch per variant; docked or floating
func (s *session) variantGeometry(geo layout.Geometry, foot fe.Footer, docked bool) (layout.Geometry, variantGeo) {
	v := variantGeo{composer: geo.Editor}

	if layoutVariant == "" {
		return geo, v
	}

	if layoutVariant != variantDock && geo.Header.H > 0 {
		top := geo.Header.Y
		geo.Chat.H += geo.Chat.Y - top
		geo.Chat.Y = top
		geo.Header = layout.Rect{}
	}

	if layoutVariant == variantBox {
		geo = boxChat(geo)
	}

	if docked {
		if layoutVariant == variantBox {
			v.area = geo.Editor // the docked dialog's box, for the row under it
		}

		return geo, v
	}

	e := geo.Editor
	v.area = e

	switch layoutVariant {
	case variantLine:
		v.activity = s.variantActivity(e.W - 2) //nolint:mnd // the indent
		if n := len(v.activity); n > 0 {
			e = layout.Rect{X: e.X, Y: e.Y + 1, W: e.W, H: e.H - 1}
			v.area = e
			v.composer = layout.Rect{X: e.X, Y: e.Y + n + 2, W: e.W, H: e.H - n - 2} //nolint:mnd // rule and gap
		}
	case variantFrame:
		e = layout.Rect{X: e.X, Y: e.Y + 1, W: e.W, H: e.H - 1}
		v.area = e
		inner := variantDockWidth(e.W)
		v.frame = true
		v.activity = s.variantActivity(inner)
		top := e.Y + 1

		if n := len(v.activity); n > 0 {
			top += n + 1
		}

		v.composer = layout.Rect{X: e.X + 2, Y: top, W: inner, H: e.Bottom() - 1 - top} //nolint:mnd // "│ "
		if piFrame {
			v.composer.X = e.X
		}
	case variantBox, variantBoxC, variantOpen:
		geo, v = s.boxGeometry(geo, foot)
	case variantMix:
		e = layout.Rect{X: e.X, Y: e.Y + 1, W: e.W, H: e.H - 1}
		v.area = e
		v.activity = s.mixStrip(foot, e.W)
		n := len(v.activity)
		v.composer = layout.Rect{X: e.X, Y: e.Y + n + 1, W: e.W, H: e.H - n - 2} //nolint:mnd // the two rules
	case variantDock:
		e = layout.Rect{X: e.X, Y: e.Y + 1, W: e.W, H: e.H - 1}
		v.area = e
		pw := panelWidth(e.W)
		v.composer = layout.Rect{X: e.X, Y: e.Y, W: variantDockWidth(e.W), H: e.H}
		v.panel = layout.Rect{X: e.Right() - pw, Y: e.Y, W: pw, H: e.H}
	default:
	}

	return geo, v
}

// putVariant draws what the variant adds around the composer, through put.
//
//nolint:cyclop,funlen,gocognit // one branch per case it draws
func (s *session) putVariant(_ layout.Geometry, v variantGeo, foot fe.Footer, put func(layout.Rect, []string, bool)) {
	p := s.palette
	live := s.live.view()
	e := v.area

	switch layoutVariant {
	case variantLine:
		if n := len(v.activity); n > 0 && style.Pi {
			put(layout.Rect{X: e.X, Y: e.Y, W: e.W, H: 1}, []string{p.Fg(style.Accent, activityTitle(live))}, false)
			put(layout.Rect{X: e.X, Y: e.Y + 1, W: e.W, H: n}, v.activity, false)
		} else if n > 0 {
			//nolint:mnd // the indent under the border
			put(layout.Rect{X: e.X + 2, Y: e.Y, W: e.W - 2, H: 1}, []string{s.rule(e.W-2, activityTitle(live))}, false)
			//nolint:mnd // the indent under the border
			put(layout.Rect{X: e.X + 2, Y: e.Y + 1, W: e.W - 2, H: n}, v.activity, false)
		}
	case variantFrame:
		if !v.frame {
			return
		}

		if piFrame {
			s.putPiFrame(v, foot, put)

			return
		}

		border := func(token style.Token, text string) string { return p.Fg(token, text) }
		edge := style.Separator
		topLeft := p.Bold(style.Primary, "TRUFFLE") + " " + border(edge, "─") + " " +
			p.Fg(style.Text, sidebar.Mode(live))
		topRight := p.Fg(style.FgMoreSubtle, activityTitle(live))
		put(layout.Rect{X: e.X, Y: e.Y, W: e.W, H: 1}, []string{borderRow(p, e.W, "╭", "╮", topLeft, topRight)}, false)

		bottomLeft := sidebar.Where(p, foot, live, e.W/2) //nolint:mnd // half the row

		bottomRight := sidebar.Meter(p, foot, live, 10, true) //nolint:mnd // a short bar
		if c := chipText(sidebar.Figures(foot, live)); c != "" {
			bottomRight += p.Fg(style.FgMoreSubtle, " · ") + p.Fg(style.TextMuted, c)
		}

		put(layout.Rect{X: e.X, Y: e.Bottom() - 1, W: e.W, H: 1},
			[]string{borderRow(p, e.W, "╰", "╯", bottomLeft, bottomRight)}, false)

		for y := e.Y + 1; y < e.Bottom()-1; y++ {
			put(layout.Rect{X: e.X, Y: y, W: 1, H: 1}, []string{border(edge, "│")}, false)
			put(layout.Rect{X: e.Right() - 1, Y: y, W: 1, H: 1}, []string{border(edge, "│")}, false)
		}

		if n := len(v.activity); n > 0 {
			//nolint:mnd // the indent under the border
			put(layout.Rect{X: e.X + 2, Y: e.Y + 1, W: v.composer.W, H: n}, v.activity, false)
			//nolint:mnd // the indent under the border
			put(layout.Rect{X: e.X + 2, Y: e.Y + 1 + n, W: v.composer.W, H: 1},
				[]string{p.Fg(style.Separator, strings.Repeat("┄", v.composer.W))}, false)
		}
	case variantMix:
		s.putMix(v, foot, put)
	case variantBox, variantBoxC, variantOpen:
		s.putBox(v, foot, put)
	case variantDock:
		if v.panel.W == 0 {
			return
		}

		for y := v.panel.Y; y < v.panel.Bottom(); y++ {
			//nolint:mnd // the gap before the panel
			put(layout.Rect{X: v.panel.X - 2, Y: y, W: 1, H: 1}, []string{p.Fg(style.Separator, "│")}, false)
		}

		put(v.panel, s.panelLines(foot, v.panel.W), false)
	default:
	}
}

// variantStatus is the line variant's row under the composer: where, the mode, then the context and figures.
func (s *session) variantStatus(foot fe.Footer, width int) string {
	p := s.palette
	live := s.live.view()
	//nolint:mnd // half the row
	left := p.Bold(style.Primary, "TRUFFLE") + "  " + sidebar.Where(p, foot, live, width/2) +
		p.Fg(style.FgMoreSubtle, "  ·  ") +
		p.Fg(style.TextMuted, "mode ") + p.Fg(style.Primary, sidebar.Mode(live))
	right := sidebar.Meter(p, foot, live, 12, true) //nolint:mnd // a short bar

	if c := chipText(sidebar.Figures(foot, live)); c != "" {
		right += p.Fg(style.FgMoreSubtle, " · ") + p.Fg(style.TextMuted, c)
	}

	return sidebar.Pad(left, right, width)
}

// variantHeader is the dock variant's header details: where, then the LSP, MCP and skill counts.
func (s *session) variantHeader(foot fe.Footer, width int) []string {
	live := s.live.view()
	//nolint:mnd,prealloc // half the header; a few details, appended in turn
	details := []string{sidebar.Where(s.palette, foot, live, width/2)}

	for _, svc := range sidebar.Services(s.palette, live) {
		details = append(details, s.palette.Fg(style.FgSubtle, svc))
	}

	return details
}

func activityTitle(live sidebar.Live) string {
	var parts []string

	if c := sidebar.RunningCount(live); c != "" {
		parts = append(parts, c)
	}

	if c := sidebar.TodoCount(live); c != "" {
		parts = append(parts, c)
	}

	return strings.Join(parts, " · ")
}

// rule is "─ title ───…" width cells wide in the separator colour.
func (s *session) rule(width int, title string) string {
	p := s.palette
	if title == "" {
		return p.Fg(style.Separator, strings.Repeat("─", width))
	}

	head := p.Fg(style.Separator, "─ ") + p.Fg(style.TextMuted, title) + " "

	return head + p.Fg(style.Separator, strings.Repeat("─", max(0, width-ansi.StringWidth(head))))
}

// borderRow is "╭─ left ───── right ─╮" width cells wide.
func borderRow(p style.Palette, width int, open, end, left, right string) string {
	edge := func(text string) string { return p.Fg(style.Separator, text) }
	room := width - 6 //nolint:mnd // "╭─ " and " ─╮"

	if right != "" {
		right = ansi.Truncate(right, max(0, room/2), style.Ellipsis) //nolint:mnd // half for each side
	}

	left = ansi.Truncate(left, max(0, room-ansi.StringWidth(right)-2), style.Ellipsis) //nolint:mnd // gaps
	fill := max(0, room-ansi.StringWidth(left)-ansi.StringWidth(right))

	if right == "" {
		return edge(open+"─ ") + left + " " + edge(strings.Repeat("─", fill+1)+end)
	}

	//nolint:mnd // the blanks around the fill
	return edge(open+"─ ") + left + " " + edge(strings.Repeat("─", max(0, fill-2))) + " " + right + edge(" ─"+end)
}

// variantHides drops the to-do widget over the composer: the variants list the to-dos with the activity.
func variantHides(lines []string) bool {
	if layoutVariant == "" {
		return false
	}

	for _, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(ansi.Strip(line)), "To-Do") {
			return true
		}
	}

	return false
}

// putPiFrame draws the frame variant in the Pi look: the activity as plain rows, then the composer between a rule that
// names the mode and what runs and a rule that gives the folder and the context.
func (s *session) putPiFrame(v variantGeo, _ fe.Footer, put func(layout.Rect, []string, bool)) {
	p := s.palette
	live := s.live.view()
	e := v.area
	c := v.composer

	if n := len(v.activity); n > 0 {
		put(layout.Rect{X: e.X, Y: e.Y, W: e.W, H: n}, v.activity, false)
	}

	focus := style.Separator

	topLeft := p.Bold(style.Accent, "truffle") + p.Fg(style.TextSubtle, " · ") + p.Fg(style.Text, sidebar.Mode(live))
	topRight := p.Fg(style.TextMuted, activityTitle(live))
	put(layout.Rect{X: e.X, Y: c.Y - 1, W: e.W, H: 1}, []string{piRule(p, focus, e.W, topLeft, topRight)}, false)

	put(layout.Rect{X: e.X, Y: c.Bottom(), W: e.W, H: 1}, []string{p.Rule(focus, e.W)}, false)
}

// piRule is "── left ──────── right ──" width cells wide.
func piRule(p style.Palette, token style.Token, width int, left, right string) string {
	edge := func(n int) string { return p.Fg(token, strings.Repeat("─", max(0, n))) }
	room := width - 6 //nolint:mnd // "── " and " ──"

	right = ansi.Truncate(right, max(0, room/2), style.Ellipsis) //nolint:mnd // half for each side
	//nolint:mnd // a blank each side
	left = ansi.Truncate(left, max(0, room-ansi.StringWidth(right)-2), style.Ellipsis)
	fill := room - ansi.StringWidth(left) - ansi.StringWidth(right)

	if right == "" {
		//nolint:mnd // a blank each side
		return edge(2) + " " + left + " " + edge(fill+2)
	}

	return edge(2) + " " + left + " " + edge(fill-2) + " " + right + " " + edge(2) //nolint:mnd // a blank each side
}
