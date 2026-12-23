package frontend

// The composer in a box: location on top, controls on the bottom and the work card inside.

import (
	"slices"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/layout"
	"github.com/8-six/piglin/frontend/livefile"
	"github.com/8-six/piglin/frontend/style"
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
func boxWidth(width int) int { return max(0, width-6) } //nolint:mnd // "│  " and "  │"

// boxExtra is the rows the box adds to the editor area.
func (s *session) boxExtra(chatW, rows int, docked bool) int { //nolint:revive // docked or floating
	if docked {
		return 0
	}

	extra := 3
	if s.workOpen {
		extra += max(0, len(s.workCard(boxWidth(chatW)))+1-rows) // a blank row above the bottom border
	}

	return extra
}

// boxGeometry places the composer inside the box.
func (s *session) boxGeometry(geo layout.Geometry, docked bool) (layout.Geometry, boxGeo) { //nolint:revive // as above
	geo = boxChat(geo)

	if docked {
		return geo, boxGeo{composer: geo.Editor, area: geo.Editor} // the docked dialog's box, for the row under it
	}

	e := geo.Editor
	e = layout.Rect{X: e.X, Y: e.Y + 1, W: e.W, H: e.H - 1}
	v := boxGeo{area: e, frame: true}
	v.composer = layout.Rect{X: e.X + boxInset, Y: e.Y + 1, W: boxWidth(e.W), H: e.H - 2} //nolint:mnd // the borders

	if s.workOpen {
		s.workTitle = ""
		v.card = s.workCard(v.composer.W)
	}

	return geo, v
}

// putBox draws the composer's frame.
func (s *session) putBox(v boxGeo, foot fe.Footer, put func(layout.Rect, []string, bool)) {
	if !v.frame { // a docked dialog has the editor's place
		return
	}

	e := v.area

	title := ""

	if s.workOpen && s.workTitle != "" {
		title = s.palette.Bold(style.Primary, s.workTitle)
	}

	put(layout.Rect{X: e.X, Y: e.Y, W: e.W, H: 1}, []string{s.boxHeading(foot, e.W, title)}, false)
	s.sides(e.Y+1, e.Bottom()-1, e, put)
	bottom := layout.Rect{X: e.X, Y: e.Bottom() - 1, W: e.W, H: 1}
	put(bottom, []string{s.boxControls(foot, bottom, true)}, false)
}

const (
	boxInset     = 3 // a corner, a dash and a space before each label, and as much before the text
	boxLabelRoom = 9 // two corners, four label spaces and at least three dashes
	minModelRoom = 4 // the context's percentage
	boxChipSep   = " " + style.DetailSeparator + " "
)

type boxChip struct{ id, text, gap string }

// boxControls fits the mode and work counts on the left and the model controls on the right.
func (s *session) boxControls(foot fe.Footer, e layout.Rect, active bool) string {
	p := s.palette
	live := s.live.view()
	mode := boxChip{id: modePick, text: p.Fg(style.TextMuted, "mode ") + p.Fg(style.Accent, livefile.Mode(live))}

	if s.hot.Hovered(modePick) {
		mode.text = p.FgHover(style.TextMuted, ansi.Strip(mode.text))
	}

	if text := s.shellText(); text != "" {
		mode = boxChip{text: p.Fg(style.BashMode, text)}
	}

	const workOverhead = 5 // the toggle, space and separator

	room := max(0, e.W-boxLabelRoom)
	rightRoom := max(0, min(room*2/3, room-ansi.StringWidth(mode.text))) //nolint:mnd // the mode is never cut

	if least := workChips(live, chipsLeast); len(least) > 0 { // the counts matter more than the model's name
		work := workOverhead + ansi.StringWidth(workChipText(least))
		rightRoom = max(min(rightRoom, minModelRoom), min(rightRoom, room-ansi.StringWidth(mode.text)-work))
	}

	right := s.boxModel(foot, rightRoom)
	rightWidth := min(ansi.StringWidth(chipText(right)), rightRoom)
	leftRoom := room - rightWidth

	const leftCapacity = 5 // mode, toggle and up to three work counts

	left := make([]boxChip, 0, leftCapacity)
	left = append(left, mode)

	counts := workChips(live, chipsWhole)
	for form := chipsShort; form <= chipsLeast; form++ {
		if ansi.StringWidth(workChipText(counts))+ansi.StringWidth(chipText(left))+workOverhead > leftRoom {
			counts = workChips(live, form)
		}
	}

	countRoom := leftRoom - workOverhead - ansi.StringWidth(chipText(left))
	for len(counts) > 1 && ansi.StringWidth(workChipText(counts)) > countRoom {
		counts = counts[:len(counts)-1] // whole counts go, as a cut one says nothing
	}

	left = append(left, s.boxWork(counts)...)
	start := e.X + boxInset
	end := e.Right() - boxInset

	return s.boxBorder(e.W, style.RoundBottomLeft, style.RoundBottomRight,
		s.fitBoxChips(left, e.Y, start, start+leftRoom, false, active),
		s.fitBoxChips(right, e.Y, end-rightWidth, end, true, active))
}

// shellText says that the composer's text goes to the shell, "" for a message. After "!!" the agent does not see the
// output.
func (s *session) shellText() string {
	ed, _ := editorNode(s.dock)
	text := strings.TrimSpace(ed.Text)

	switch {
	case strings.HasPrefix(text, "!!"):
		return "bash, not shown to the agent"
	case strings.HasPrefix(text, "!"):
		return "bash"
	default:
		return ""
	}
}

// edgeToken is the colour of the box.
func (s *session) edgeToken() style.Token {
	if s.shellText() != "" {
		return style.BashMode
	}

	return style.Separator
}

// chipText joins the painted chips with room for the separator.
func chipText(chips []boxChip) string {
	var out strings.Builder

	for _, chip := range chips {
		_, _ = out.WriteString(chip.gap + chip.text) // a strings.Builder write cannot fail
	}

	return out.String()
}

// fitBoxChips clips only the exposed edge of the group and registers the cells that remain on screen.
func (s *session) fitBoxChips(chips []boxChip, y, left, right int, alignRight, active bool) string { //nolint:revive,lll // alignment and input
	col := left
	room := right - left

	if alignRight {
		chips = fitRightChips(chips, room)
		col = right - ansi.StringWidth(chipText(chips))
	}

	if active {
		for _, chip := range chips {
			n := ansi.StringWidth(chip.text)
			col += ansi.StringWidth(chip.gap)

			if chip.id != "" {
				s.hot.Add(hotTarget{ID: chip.id, Row: y, From: max(col, left), To: min(col+n, right)})
			}

			col += n
		}
	}

	return ansi.Truncate(chipText(chips), room, style.Ellipsis)
}

// fitRightChips gives the rightmost control room first, shortening the first visible label if needed.
func fitRightChips(chips []boxChip, room int) []boxChip {
	for i := len(chips) - 1; i >= 0; i-- {
		n := ansi.StringWidth(chips[i].text)
		if n > room {
			chips[i].text = ansi.Truncate(chips[i].text, max(0, room), style.Ellipsis)
			chips = chips[i:]

			if chips[0].text == "" {
				chips = chips[1:]
			}

			break
		}

		room -= n + ansi.StringWidth(chips[i].gap)
	}

	if len(chips) > 0 {
		chips[0].gap = ""
	}

	return chips
}

// boxBorder is "╭─ left ──────── right ─╮". Callers budget the labels.
func (s *session) boxBorder(width int, open, end, left, right string) string {
	token := s.edgeToken()
	edge := func(text string) string { return s.palette.Fg(token, text) }
	room := max(0, width-4) //nolint:mnd // the corner and a dash at each end

	if right != "" {
		right = " " + right + " "
	}

	if left != "" {
		left = " " + left + " "
	}

	fill := max(0, room-ansi.StringWidth(left)-ansi.StringWidth(right))

	rule := style.SectionSeparator

	return ansi.Truncate(edge(open+rule)+left+edge(strings.Repeat(rule, fill))+right+edge(rule+end), width, "")
}

// withoutTodoWidget drops the to-do widget, which the box's work card replaces, with the rows it wraps to on a narrow
// screen. PiG sends it in one node with the queued messages, each of which starts with a label.
func withoutTodoWidget(lines []string) []string {
	inside := false

	return slices.DeleteFunc(slices.Clone(lines), func(line string) bool {
		text := strings.TrimSpace(ansi.Strip(line))

		switch {
		case strings.HasPrefix(text, "To-Do "):
			inside = true
		case text == "", strings.Contains(text, ": "), strings.HasPrefix(text, "↳"):
			inside = false
		default:
		}

		return inside
	})
}
