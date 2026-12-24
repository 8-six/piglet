package frontend

// The composer: the location above it, the status row below, and between them the text after
// its prompt, or the work card on a surface.

import (
	"slices"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/corestate"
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

// boxWidth is the width the composer's text gets inside a chat column width cells wide.
func boxWidth(width int) int { return max(0, width-editor.PromptCells-boxInset) }

// cardWidth is boxWidth for the work card, which has no prompt.
func cardWidth(width int) int { return max(0, width-2*boxInset) }

// boxExtra is the rows the box adds to the editor area.
func (s *session) boxExtra(chatW, rows int, docked bool) int { //nolint:revive // docked or floating
	if docked {
		return 0
	}

	const around = 3 // the gap above, the location and the status row

	extra := around + s.boxGap()
	if s.workOpen {
		extra += max(0, len(s.workCard(cardWidth(chatW)))+1-rows-s.boxGap()) // a blank row under the card
	}

	return extra
}

// boxGap is the blank row between the text and the status row, which a short terminal does without.
func (s *session) boxGap() int {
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
	v.composer = layout.Rect{
		X: e.X + editor.PromptCells, Y: e.Y + 1, W: boxWidth(e.W), H: e.H - 2 - s.boxGap(),
	}

	if s.workOpen {
		v.composer = layout.Rect{X: e.X + boxInset, Y: e.Y + 1, W: cardWidth(e.W), H: e.H - 2} //nolint:mnd // as above
		s.workTitle = ""
		v.card = s.workCard(v.composer.W)
	}

	return geo, v
}

// putBox draws the rows and the surface around the composer's text.
func (s *session) putBox(v boxGeo, foot fe.Footer, put func(layout.Rect, []string, bool)) {
	if !v.shown { // a docked dialog has the editor's place
		return
	}

	e := v.area

	title := ""

	if s.workOpen && s.workTitle != "" {
		title = s.palette.Bold(style.AccentText, s.workTitle)
	}

	put(layout.Rect{X: e.X, Y: e.Y, W: e.W, H: 1}, []string{s.boxHeading(foot, e.W, title)}, false)

	if s.workOpen {
		s.sides(v, put)
	} else {
		s.prompts(v, put)
	}

	bottom := layout.Rect{X: e.X, Y: e.Bottom() - 1, W: e.W, H: 1}
	put(bottom, []string{s.boxControls(foot, bottom, true)}, false)
}

// prompts draws the column before the text. The queued messages above the text have none, nor has a form of PiG, such
// as the one of /bug, that stands in the editor's place.
func (s *session) prompts(v boxGeo, put func(layout.Rect, []string, bool)) {
	ed, ok := editorNode(s.dock)
	if !ok && len(s.dock) > 0 && !s.floatingOpen() { // a dialog of an extension takes the editor away too
		return
	}

	prompt := editor.Prompt{Shell: s.shellText() != "", Focused: !s.floatingOpen()}
	first := s.editorRow

	opt := editor.Options{Blocks: s.live.cfg.ImageChips(), Rows: s.maxTextRows()}
	if v.composer.H-first >= opt.Rows && editor.Scrolled(ed.Text, ed.Cursor, v.composer.W, opt) {
		first = -1
	}

	for i := s.editorRow; i < v.composer.H; i++ {
		at := layout.Rect{X: v.area.X, Y: v.composer.Y + i, W: editor.PromptCells, H: 1}
		put(at, []string{prompt.Row(s.palette, i == first)}, false)
	}
}

// sides draws the cells of the work card's surface beside its text.
func (s *session) sides(v boxGeo, put func(layout.Rect, []string, bool)) {
	side := s.palette.Panel(style.Surface, "", boxInset)

	for y := v.composer.Y; y < v.composer.Bottom(); y++ {
		put(layout.Rect{X: v.area.X, Y: y, W: boxInset, H: 1}, []string{side}, false)
		put(layout.Rect{X: v.composer.Right(), Y: y, W: boxInset, H: 1}, []string{side}, false)
	}
}

// onSurface paints the rows of the work card, and the empty rows under them, on the surface.
func (s *session) onSurface(rows []string, r layout.Rect) []string {
	out := make([]string, max(0, r.H))
	for i := range out {
		row := ""
		if i < len(rows) {
			row = rows[i]
		}

		out[i] = s.palette.Panel(style.Surface, row, r.W)
	}

	return out
}

const (
	boxInset     = 2 // before all text of the chat
	boxLabelRoom = 6 // the insets and the least gap between the two ends of a row
	minModelRoom = 4 // the context's percentage
	boxChipSep   = " " + style.DetailSeparator + " "
)

type boxChip struct{ id, text, gap string }

// boxControls fits the mode and work counts on the left and the model controls on the right.
func (s *session) boxControls(foot fe.Footer, e layout.Rect, active bool) string {
	p := s.palette
	live := s.live.view()
	mode := boxChip{id: modePick, text: p.Fg(style.TextMuted, "mode "+corestate.DefaultMode)}

	if name := corestate.Mode(live); name != corestate.DefaultMode { // a badge, as it changes what the agent may do
		mode.text = p.Fg(style.TextMuted, "mode") + style.Strong(p.Fill(style.InfoBg, style.Info, " "+name+" "))
	}

	if s.hot.Hovered(modePick) {
		mode.text = p.Hovered(style.TextMuted, ansi.Strip(mode.text))
	}

	if text := s.shellText(); text != "" {
		mode = boxChip{text: p.Fg(style.AccentText, text)}
	}

	const workOverhead = 3 // the separator

	room := max(0, e.W-boxLabelRoom)
	rightRoom := max(0, min(room*2/3, room-ansi.StringWidth(mode.text))) //nolint:mnd // the mode is never cut

	if least := workChips(live, chipsLeast); len(least) > 0 { // the counts matter more than the model's name
		work := workOverhead + ansi.StringWidth(workChipText(least))
		rightRoom = max(min(rightRoom, minModelRoom), min(rightRoom, room-ansi.StringWidth(mode.text)-work))
	}

	right := s.boxModel(foot, rightRoom)
	rightWidth := min(ansi.StringWidth(chipText(right)), rightRoom)
	leftRoom := room - rightWidth

	const leftCapacity = 4 // mode and up to three work counts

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

	return boxRow(e.W,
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

// boxRow is a row with left at the text's column and right at the other end. Callers budget the labels.
func boxRow(width int, left, right string) string {
	inset := strings.Repeat(" ", boxInset)
	gap := max(0, width-2*boxInset-ansi.StringWidth(left)-ansi.StringWidth(right))

	return ansi.Truncate(inset+left+strings.Repeat(" ", gap)+right, width, "")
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
