package frontend

// The box layout's chat columns and its work card (TRUFFLE_STYLE=mix, TRUFFLE_LAYOUT=box): the counts on the
// box's top border open a card that lists the subagents, the background jobs and the to-dos in the composer's place,
// as OpenCode does. A prototype, not part of the shipped frontend.

import (
	"strconv"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/editor"
	"github.com/8-six/truffle/frontend/layout"
	"github.com/8-six/truffle/frontend/modelpicker"
	"github.com/8-six/truffle/frontend/sidebar"
	"github.com/8-six/truffle/frontend/style"
)

const (
	kindWork   = "work" // the counts on the box's top border
	workTarget = "card"
)

// boxChat lines the chat up with the composer under it: the same columns, no frame of its own, so a user message's
// rail and the tool panels sit on the composer's border column and the scrollbar on its right border.
func boxChat(geo layout.Geometry) layout.Geometry {
	geo.Chat.X, geo.Chat.W = geo.Editor.X+1, max(1, geo.Editor.W-2) //nolint:mnd // one column in from each border

	return geo
}

// sides draws the left and right borders of r from row top to row bottom, bottom excluded.
func (s *session) sides(top, bottom int, r layout.Rect, put func(layout.Rect, []string, bool)) {
	edge := s.palette.Fg(style.Separator, "│")

	for y := top; y < bottom; y++ {
		put(layout.Rect{X: r.X, Y: y, W: 1, H: 1}, []string{edge}, false)
		put(layout.Rect{X: r.Right() - 1, Y: y, W: 1, H: 1}, []string{edge}, false)
	}
}

// boxModel is "faux/faux-1 · high · 7% 9.7k/128k" for the box's bottom border: the model and the thinking level open their
// pickers, the context its overlay.
func (s *session) boxModel(foot fe.Footer) string {
	p := s.palette
	sep := p.Fg(style.FgMoreSubtle, " · ")
	model, _ := s.helpModel(foot.Model)

	if foot.Model == "" || foot.Model == "unknown" {
		model = ""
	}

	parts := []string{}

	switch provider, id, found := strings.Cut(s.modelSpec(foot), "/"); {
	case model == "":
	case style.Mix && found: // "provider/model", so the box says where the model comes from
		parts = append(parts, s.hot.Paint(p, modelpicker.PickModel, style.TextMuted, provider+"/")+
			s.hot.Paint(p, modelpicker.PickModel, style.Text, id))
	default:
		parts = append(parts, s.hot.Paint(p, modelpicker.PickModel, style.Text, model))
	}

	if thinking := helpThinkingLabel(foot.ThinkingLevel); thinking != "" && model != "" {
		parts = append(parts, s.hot.Paint(p, modelpicker.PickThinking, style.TextMuted, thinking))
	}

	if m := sidebar.Meter(p, foot, s.live.view(), 0, false); m != "" {
		parts = append(parts, m)
	}

	return strings.Join(parts, sep)
}

// modelSpec is the selected model as "provider/model", the way the model picker spells it: the list's current model
// when it is this one, else the footer's provider and id, else the bare id.
func (s *session) modelSpec(foot fe.Footer) string {
	if current := s.chooseList().Current; strings.HasSuffix(current, "/"+foot.Model) {
		return current
	}

	if foot.Provider != "" {
		return foot.Provider + "/" + foot.Model
	}

	return foot.Model
}

// hotBoxModel registers the parts of boxModel's text, which ends three cells before the right edge of e on row y.
func (s *session) hotBoxModel(foot fe.Footer, text string, e layout.Rect, y int) {
	plain := ansi.Strip(text)
	start := e.X + e.W - 3 - ansi.StringWidth(plain) //nolint:mnd // " ─╯" after the text

	parts := strings.Split(plain, " · ")
	model, _ := s.helpModel(foot.Model)
	ids := []string{}

	if foot.Model != "" && foot.Model != "unknown" && model != "" {
		ids = append(ids, modelpicker.PickModel)

		if helpThinkingLabel(foot.ThinkingLevel) != "" {
			ids = append(ids, modelpicker.PickThinking)
		}
	}

	ids = append(ids, hotID(kindContext, contextTarget))

	for i, part := range parts {
		if i >= len(ids) {
			break
		}

		w := ansi.StringWidth(part)
		s.hot.Add(hotTarget{ID: ids[i], Row: y, From: start, To: start + w})
		start += w + 3 //nolint:mnd // " · "
	}
}

// todoDone is "1 of 4".
func (s *session) todoDone(live sidebar.Live) string {
	done := 0

	for _, t := range live.Tasks {
		if t.Status == "completed" || t.Status == "done" {
			done++
		}
	}

	return strconv.Itoa(done) + " of " + strconv.Itoa(len(live.Tasks))
}

// bgCommands are the commands pig-background's status names, one per running job.
func bgCommands(foot fe.Footer) []string {
	text := bgJobs(foot)
	if text == "" {
		return nil
	}

	_, list, found := strings.Cut(text, " · ")
	if !found {
		return nil
	}

	return strings.Split(list, ", ")
}

// boxHelpRow is the row under the box: the branch and folder on the left, the keys on the right.
func (s *session) boxHelpRow(foot fe.Footer, area layout.Rect, statuses []string) string {
	e := s.vgeo.area
	lead := max(0, e.X+2-area.X)                                      //nolint:mnd // under the composer's text
	width := max(0, min(area.W, e.Right()-2-area.X)-lead)             //nolint:mnd // ending where the composer's text ends
	where := sidebar.Where(s.palette, foot, s.live.view(), width*2/5) //nolint:mnd // two fifths of the row
	room := max(0, width-ansi.StringWidth(where)-2)                   //nolint:mnd // a gap
	hints := editor.HelpRow(s.palette, room, statuses, s.editorState())

	switch {
	case s.floatingOpen(): // the dialog has its own key row; one row of keys at a time
		hints = ""
	case s.workOpen:
		hints = s.workHintRow(room)
	case len(s.waitHints) > 0:
		hints = s.fitHints(s.waitHints, room, "choose", "select")
	case s.dockHints != "":
		hints = s.dockHints
	}

	return strings.Repeat(" ", lead) + sidebar.Pad(where, hints, width)
}

// liftHints takes a docked component's key row off its bottom, so the row under the box shows the keys: the last row
// when it reads as hints ("move • choose") under a blank row. It returns the lines unchanged otherwise.
func liftHints(lines []string) (body []string, hints string) {
	n := len(lines)
	if n < 3 { //nolint:mnd // a row, the blank row and the hints
		return lines, ""
	}

	last := ansi.Strip(lines[n-1])
	if strings.TrimSpace(ansi.Strip(lines[n-2])) != "" || !strings.Contains(last, " • ") {
		return lines, ""
	}

	lead := len(last) - len(strings.TrimLeft(last, " "))
	text := ansi.TruncateLeft(lines[n-1], lead, "")

	return lines[:n-2], ansi.Truncate(text, ansi.StringWidth(strings.TrimSpace(last)), "")
}

// boxDocked is a docked component as the box layout draws it: its key row moves under the box.
func (s *session) boxDocked(o fe.Overlay) fe.Overlay {
	if layoutVariant != "box" {
		return o
	}

	o.Lines, s.dockHints = liftHints(o.Lines)

	return o
}

// floatingOpen reports whether a dialog floats over the chat: a viewer, a picker, the settings or an extension's
// overlay that does not take the composer's place.
func (s *session) floatingOpen() bool {
	if s.viewerOpen() || s.choose.open || s.localSettings {
		return true
	}

	for _, e := range s.dock {
		if n, ok := e.node.(fe.Selector); ok && waitsInBox() && dialog.IsPermission(n) {
			continue // drawn in the composer's place
		}

		if isPickerEntry(e) && !s.drawsNative(e.id) {
			return true
		}
	}

	for _, e := range s.overlay {
		if o, ok := e.node.(fe.Overlay); ok && !isDocked(o) && !s.hidesReport(e.id) {
			return true
		}
	}

	return false
}

// boxDockGap is the blank row the box layout keeps between the chat and a docked dialog, as it does above the box.
func boxDockGap() int {
	if layoutVariant == "box" {
		return 1
	}

	return 0
}

// boxDockLines draws a docked component in the box: the same borders as the composer's, the component's title on the
// left of the top border and the counts on its right, the mode and the model on the bottom border, and a blank row
// above the bottom border. Source maps body rows to the component's rows, as dialog.Docked's does.
func (s *session) boxDockLines(o fe.Overlay, width int) dialog.Block {
	block := dialog.Docked(s.palette, o, width)
	if layoutVariant != "box" || len(block.Lines) < 2 { //nolint:mnd // the two borders
		return block
	}

	p := s.palette
	foot := s.currentFooter()
	title := s.boxTitle(foot)

	left := ""
	if t, ok := dialog.LiftedTitle(o.Lines); ok {
		left = p.Bold(style.Primary, t)
	}

	counts := title.counts
	if ansi.StringWidth(counts) > (width-6)/2 { //nolint:mnd // half the border, past the corners
		counts = shortWorkTitle(s.live.view(), foot)
	}

	if counts != "" {
		counts = p.Fg(style.TextMuted, "▸ "+counts)
	}

	body := block.Lines[1 : len(block.Lines)-1]
	for len(body) > 0 && strings.Trim(ansi.Strip(body[len(body)-1]), "│ ") == "" {
		body = body[:len(body)-1]
	}

	edge := p.Fg(style.Separator, "│")
	lines := make([]string, 0, len(body)+3) //nolint:mnd // the borders and the blank row
	lines = append(lines, boxBorder(p, width, "╭", "╮", left, counts))
	lines = append(lines, body...)
	lines = append(lines, edge+strings.Repeat(" ", max(0, width-2))+edge) //nolint:mnd // the two sides
	lines = append(lines, boxBorder(p, width, "╰", "╯", title.mode, title.model))
	block.Lines = lines

	return block
}
