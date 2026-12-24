package frontend

// The composer: a frame like that of an overlay with the text or a work card in it, and the status row under it.

import (
	"slices"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/corestate"
	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/editor"
	"github.com/8-six/piglin/frontend/layout"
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
	composer layout.Rect // the text, or the card
	area     layout.Rect // the editor area minus the gap above it
	shown    bool        // false while a docked dialog has the editor's place
	card     []string    // the work card that shows in the composer's place
}

const (
	boxInset     = 2 // before all text of the chat: in the box, the border and a space
	boxBorders   = 2 // rows or cells, one on each side
	boxLabelCol  = 3 // a corner, a dash and a space before a label on the border
	boxLabelRoom = 9 // two corners, four label spaces and at least three dashes
	statusGap    = 2 // the least cells between the two ends of the status row
	minModelRoom = 4 // the context's percentage
	boxChipSep   = " " + style.DetailSeparator + " "
)

// boxWidth is the width the text or the work card gets inside a chat column width cells wide.
func boxWidth(width int) int { return max(0, width-2*boxInset) }

// boxExtra is the rows the box adds to the editor area.
func (s *session) boxExtra(chatW, rows int, docked bool) int { //nolint:revive // docked or floating
	if docked {
		return 0
	}

	extra := 1 + boxBorders + s.statusRows() // the gap above
	if s.workOpen {
		extra += max(0, len(s.workCard(boxWidth(chatW)))+1-rows) // a blank row under the card
	}

	return extra
}

// statusRows is the row under the box, which a short terminal does without.
func (s *session) statusRows() int {
	if s.rows < layout.Short {
		return 0
	}

	return 1
}

// minTextRows is the least rows of the text.
func (s *session) minTextRows() int {
	if s.rows < layout.Short {
		return editor.ShortTextRows
	}

	return editor.MinTextRows
}

// maxTextRows is the most rows of the text, which leaves the chat at least half of the screen.
func (s *session) maxTextRows() int {
	return min(editor.MaxTextRows, max(s.minTextRows(), s.rows/2-3)) //nolint:mnd // the rows around the text
}

// boxGeometry places the composer inside the box.
func (s *session) boxGeometry(geo layout.Geometry, docked bool) (layout.Geometry, boxGeo) { //nolint:revive // as above
	if docked {
		return geo, boxGeo{composer: geo.Editor, area: geo.Editor} // for the row under the dialog
	}

	e := geo.Editor
	e = layout.Rect{X: e.X, Y: e.Y + 1, W: e.W, H: e.H - 1}
	v := boxGeo{area: e, shown: true}
	v.composer = layout.Rect{X: e.X + boxInset, Y: e.Y + 1, W: boxWidth(e.W), H: e.H - boxBorders - s.statusRows()}

	if s.workOpen {
		s.workTitle = ""
		v.card = s.workCard(v.composer.W)
	}

	return geo, v
}

// putBox draws the frame around the composer and the row under it.
func (s *session) putBox(v boxGeo, foot fe.Footer, put func(layout.Rect, []string)) {
	if !v.shown { // a docked dialog has the editor's place
		return
	}

	title := ""
	if s.workOpen {
		title = s.workTitle
	}

	row := layout.Rect{X: v.area.X, Y: v.area.Y, W: v.area.W, H: 1}
	put(row, []string{s.boxTop(row.W, title)})

	left, right := s.boxSides()
	for row.Y = v.composer.Y; row.Y < v.composer.Bottom(); row.Y++ {
		put(layout.Rect{X: row.X, Y: row.Y, W: boxInset, H: 1}, []string{left})
		put(layout.Rect{X: v.composer.Right(), Y: row.Y, W: boxInset, H: 1}, []string{right})
	}

	put(row, []string{s.boxControls(foot, row, true)})

	if s.statusRows() > 0 {
		row.Y++
		put(row, []string{s.boxStatus(foot, row, true)})
	}
}

// boxSides are the cells of the box before and after its text.
func (s *session) boxSides() (left, right string) {
	edge := s.raised.Fg(s.edgeToken(), style.FrameVertical)

	return s.raised.Panel(style.Overlay, edge+" ", boxInset), s.raised.Panel(style.Overlay, " "+edge, boxInset)
}

// boxed is a row of a docked component between the sides of the box.
func (s *session) boxed(row string, width int) string {
	edge := s.raised.Fg(s.edgeToken(), style.FrameVertical)

	return s.raised.Panel(style.Overlay, edge+dialog.PadTo(row, max(0, width-boxBorders))+edge, width)
}

// boxFilled paints rows, and the empty rows under them, in the box's fill.
func (s *session) boxFilled(rows []string, r layout.Rect) []string {
	out := make([]string, max(0, r.H))
	for i := range out {
		row := ""
		if i < len(rows) {
			row = rows[i]
		}

		out[i] = s.raised.Panel(style.Overlay, row, r.W)
	}

	return out
}

// edgeToken is the colour of the box: that of an overlay until enter does something else than send to the agent's
// default mode.
func (s *session) edgeToken() style.Token {
	switch {
	case s.shellText() != "":
		return style.Warning
	case corestate.Mode(s.live.view()) != corestate.DefaultMode:
		return style.Accent
	default:
		return style.BorderStrong
	}
}

// boxBorder is "╭─ left ──────── right ─╮". Callers budget the labels.
func (s *session) boxBorder(width int, open, end, left, right string) string {
	edge := func(text string) string { return s.raised.Fg(s.edgeToken(), text) }
	rule := style.FrameHorizontal

	if right != "" {
		right = " " + right + " "
	}

	if left != "" {
		left = " " + left + " "
	}

	fill := max(0, width-2*(boxLabelCol-1)-ansi.StringWidth(left)-ansi.StringWidth(right))
	row := edge(open+rule) + left + edge(strings.Repeat(rule, fill)) + right + edge(rule+end)

	return s.raised.Panel(style.Overlay, row, width)
}

// boxTop is the upper border: the title of what is open in the composer's place and its keys.
func (s *session) boxTop(width int, title string) string {
	room := max(0, width-boxLabelRoom)

	if title != "" {
		title = s.raised.Bold(style.Text, ansi.Truncate(title, room, style.Ellipsis))
	}

	return s.boxBorder(width, style.FrameTopLeft, style.FrameTopRight, title,
		s.boxKeys(max(0, room-ansi.StringWidth(title))))
}

type boxChip struct{ id, text, gap string }

// boxControls is the lower border: the mode, and the model with its effort. Without a status row it has the counts and
// the context too.
func (s *session) boxControls(foot fe.Footer, e layout.Rect, active bool) string {
	p := s.raised
	live := s.live.view()
	alone := s.statusRows() == 0
	mode := boxChip{id: modePick, text: p.Fg(style.TextMuted, "mode "+corestate.DefaultMode)}

	if name := corestate.Mode(live); name != corestate.DefaultMode {
		mode.text = p.Fg(style.TextMuted, "mode ") + p.Bold(style.AccentText, name)
	}

	if s.hot.Hovered(modePick) {
		mode.text = p.Hovered(style.TextMuted, ansi.Strip(mode.text))
	}

	if text := s.shellText(); text != "" {
		mode = boxChip{text: p.Bold(style.Warning, text)}
	}

	room := max(0, e.W-boxLabelRoom)
	rightRoom := max(0, room-ansi.StringWidth(mode.text)) // the mode is never cut

	if least := workChips(live, chipsLeast); alone && len(least) > 0 { // the counts matter more than the model's name
		work := ansi.StringWidth(boxChipSep + workChipText(least))
		rightRoom = max(min(rightRoom, minModelRoom), rightRoom-work)
	}

	right := s.boxModel(p, foot, rightRoom, alone)
	rightWidth := min(ansi.StringWidth(chipText(right)), rightRoom)
	leftRoom := room - rightWidth
	left := []boxChip{mode}

	if alone {
		left = append(left, s.boxWork(p, fitCounts(live, leftRoom-ansi.StringWidth(mode.text+boxChipSep)))...)
	}

	start := e.X + boxLabelCol
	end := e.Right() - boxLabelCol

	return s.boxBorder(e.W, style.FrameBottomLeft, style.FrameBottomRight,
		s.fitBoxChips(left, e.Y, start, start+leftRoom, false, active),
		s.fitBoxChips(right, e.Y, end-rightWidth, end, true, active))
}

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

// fitCounts are the work counts in the longest form that fits in room, without the last ones when none does.
func fitCounts(live corestate.Live, room int) []workChip {
	counts := workChips(live, chipsWhole)
	for form := chipsShort; form <= chipsLeast && ansi.StringWidth(workChipText(counts)) > room; form++ {
		counts = workChips(live, form)
	}

	for len(counts) > 1 && ansi.StringWidth(workChipText(counts)) > room {
		counts = counts[:len(counts)-1] // whole counts go, as a cut one says nothing
	}

	return counts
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
