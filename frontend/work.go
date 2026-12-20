package frontend

// The box's chat column and its work card: the counts on the box's bottom border open a card that lists the subagents,
// the background jobs and the to-dos in the composer's place, as OpenCode does.

import (
	"cmp"
	"strconv"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/editor"
	"github.com/8-six/truffle/frontend/layout"
	"github.com/8-six/truffle/frontend/livefile"
	"github.com/8-six/truffle/frontend/modelpicker"
	"github.com/8-six/truffle/frontend/states"
	"github.com/8-six/truffle/frontend/style"
)

const (
	kindWork   = "work" // the counts on the box's bottom border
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

// boxModel paints the model, reasoning effort and context controls on the bottom border.
func (s *session) boxModel(foot fe.Footer) []boxChip {
	p := s.palette

	var parts []boxChip

	if foot.Model != "" && foot.Model != modelUnknown {
		provider, model := s.boxModelNames(foot)
		label := model

		if provider != "" {
			label = provider + " / " + model
		}

		parts = append(parts, boxChip{
			id:   modelpicker.PickModel,
			text: s.hot.Paint(p, modelpicker.PickModel, style.TextMuted, label),
		})

		if thinking := helpThinkingLabel(foot.ThinkingLevel); thinking != "" {
			parts = append(parts, boxChip{
				id: modelpicker.PickThinking, gap: boxChipSep,
				text: s.hot.Paint(p, modelpicker.PickThinking, style.TextMuted, thinking),
			})
		}
	}

	if m := livefile.Meter(p, foot, s.live.view(), 0, false); m != "" {
		id := hotID(kindContext, contextTarget)
		if s.hot.Hovered(id) {
			m = p.FgHover(style.TextMuted, ansi.Strip(m))
		}

		chip := boxChip{id: id, text: m}
		if len(parts) > 0 {
			chip.gap = boxChipSep
		}

		parts = append(parts, chip)
	}

	return parts
}

// boxModelNames resolves display names by qualified ID so a stale report cannot name another provider's model.
func (s *session) boxModelNames(foot fe.Footer) (provider, model string) {
	list := s.chooseList()
	provider, model = foot.Provider, foot.Model

	if provider == "" {
		spec := model
		if strings.HasSuffix(list.Current, "/"+model) {
			spec = list.Current
		}

		if p, id, ok := strings.Cut(spec, "/"); ok {
			provider, model = p, id
		}
	} else {
		model = strings.TrimPrefix(model, provider+"/")
	}

	for _, m := range list.Available {
		if m.Provider == provider && m.ID == model {
			return cmp.Or(m.ProviderName, provider), m.Title()
		}
	}

	return provider, model
}

// todoDone is "1 of 4".
func (s *session) todoDone(live livefile.Live) string {
	done := 0

	for _, t := range live.Tasks {
		if t.Status == todoCompleted || t.Status == todoDone {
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

// boxHeading puts the location on the top border, beside any docked title, notice or contextual actions.
func (s *session) boxHeading(foot fe.Footer, width int, title string) string {
	room := max(0, width-boxLabelRoom)
	detailRoom := room - room/2 //nolint:mnd // reserve at least half for the location
	right := ansi.Truncate(s.boxDetail(foot, detailRoom), detailRoom, style.Ellipsis)
	room -= ansi.StringWidth(right)

	left := title

	if title != "" {
		left += boxChipSep
	}

	where := livefile.Where(s.palette, foot, s.live.view(), max(0, room-ansi.StringWidth(left)))
	if where != "" {
		left += where
	} else {
		left = title
	}

	left = ansi.Truncate(left, room, style.Ellipsis)

	return boxBorder(s.palette, width, style.RoundTopLeft, style.RoundTopRight, left, right)
}

// boxDetail gives notices and actions for the open page room before extension statuses.
func (s *session) boxDetail(foot fe.Footer, room int) string {
	switch {
	case s.mouse.toast != "":
		return states.Toast(s.palette, s.mouse.toast, toastKind(s.mouse.toastLevel), room)
	case s.floatingOpen(): // the dialog has its own key row; one row of keys at a time
		return ""
	case len(s.waitHints) > 0:
		return s.fitHints(s.waitHints, room, "choose", "select")
	case s.dockHints != "":
		return s.dockHints
	case s.workOpen:
		return s.workHintRow(room)
	case s.live.cfg.ShowStatuses():
		return editor.StatusRow(s.palette, room, mixStatuses(foot.ExtensionStatuses))
	default:
		return ""
	}
}

// liftHints takes a docked component's key row off its bottom, so the top border shows the keys: the last row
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

// boxDocked is a docked component as the box layout draws it: its keys move to the top border.
func (s *session) boxDocked(o fe.Overlay) fe.Overlay {
	o.Lines, s.dockHints = liftHints(o.Lines)

	return o
}

// floatingOpen reports whether a dialog floats over the chat: a viewer, a picker, the settings or an extension's
// overlay that does not take the composer's place.
//
//nolint:cyclop // one branch per page of the floating card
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
	return 1
}

// boxDockLines frames a docked component with its title on top and a blank row above the bottom border.
func (s *session) boxDockLines(o fe.Overlay, width int) dialog.Block {
	block := dialog.Docked(s.palette, o, width)
	if len(block.Lines) < 2 { //nolint:mnd // a top and a bottom border at least
		return block
	}

	p := s.palette
	foot := s.currentFooter()

	left := ""
	if t, ok := dialog.LiftedTitle(o.Lines); ok {
		left = p.Bold(style.Primary, t)
	}

	body := block.Lines[1 : len(block.Lines)-1]
	for len(body) > 0 && strings.Trim(ansi.Strip(body[len(body)-1]), "│ ") == "" {
		body = body[:len(body)-1]
	}

	edge := p.Fg(style.Separator, "│")
	lines := make([]string, 0, len(body)+3) //nolint:mnd // the borders and the blank row
	lines = append(lines, s.boxHeading(foot, width, left))
	lines = append(lines, body...)
	lines = append(lines, edge+strings.Repeat(" ", max(0, width-2))+edge) //nolint:mnd // the two sides
	lines = append(lines, s.boxControls(foot, layout.Rect{W: width}, false))
	block.Lines = lines

	return block
}
