package frontend

// The work card lists subagents, jobs and to-dos in place of the composer.

import (
	"slices"
	"strconv"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/corestate"
	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/layout"
	"github.com/8-six/piglin/frontend/modelpicker"
	"github.com/8-six/piglin/frontend/style"
)

const kindWork = "work" // the counts on the box's bottom border

// boxModel paints the model and reasoning effort controls, and with context those figures. When they do not fit in
// room, whole parts go: the effort, the provider's name, the context's token counts, then the model's name once too
// little of it would show.
//
//nolint:revive // context is a part of the row
func (s *session) boxModel(p style.Palette, foot fe.Footer, room int, context bool) []boxChip {
	var chips []boxChip

	for drop := range 4 { // nothing, then one more part each time
		chips = s.modelChips(p, foot, drop < 1, drop < 2) //nolint:mnd // the order the parts go in
		if context {
			chips = joinChips(chips, s.contextChips(p, foot, drop < 3)) //nolint:mnd // as above
		}

		if ansi.StringWidth(chipText(chips)) <= room {
			return chips
		}
	}

	if last := len(chips) - 1; context && last > 0 && room < leastModelRoom {
		chips = chips[last:]
		chips[0].gap = ""
	}

	return chips
}

// joinChips puts right after left, with a separator between them.
func joinChips(left, right []boxChip) []boxChip {
	if len(left) > 0 && len(right) > 0 {
		right[0].gap = boxChipSep
	}

	return append(left, right...)
}

// leastModelRoom is the room in which a cut model name still says which model it is, beside the context's percentage.
const leastModelRoom = 15

// modelChips are the controls with the parts asked for.
//
//nolint:revive // each flag is a part of the row
func (s *session) modelChips(p style.Palette, foot fe.Footer, effort, named bool) []boxChip {
	var parts []boxChip

	if hasModel(foot) {
		provider, label := modelID(foot, s.chooseList().Current)
		if provider != "" && named {
			label = provider + "/" + label
		}

		parts = append(parts, boxChip{
			id:   modelpicker.PickModel,
			text: s.hot.Paint(p, modelpicker.PickModel, style.TextMuted, label),
		})

		if thinking := helpThinkingLabel(foot.ThinkingLevel); thinking != "" && effort {
			parts = append(parts, boxChip{
				id: modelpicker.PickThinking, gap: boxChipSep,
				text: s.hot.Paint(p, modelpicker.PickThinking, style.TextMuted, thinking),
			})
		}
	}

	return parts
}

// contextChips is the control with the context's percentage, and with its token counts if asked for.
func (s *session) contextChips(p style.Palette, foot fe.Footer, counts bool) []boxChip { //nolint:revive // a part
	m := corestate.Meter(p, foot, s.live.view(), 0, false)
	if m == "" {
		return nil
	}

	if !counts {
		m, _, _ = strings.Cut(m, " ")
	}

	id := hotID(kindContext, contextTarget)
	if s.hot.Hovered(id) {
		m = p.Hovered(style.TextMuted, ansi.Strip(m))
	}

	return []boxChip{{id: id, text: m}}
}

// hasModel reports whether PiG has a model to talk to.
func hasModel(foot fe.Footer) bool { return foot.Model != "" && foot.Model != modelUnknown }

// modelID is the provider and the model of the footer. PiG leaves the provider out while only one is connected;
// current, the qualified ID of the model in use, then has it.
func modelID(foot fe.Footer, current string) (provider, model string) {
	if foot.Provider != "" {
		return foot.Provider, strings.TrimPrefix(foot.Model, foot.Provider+"/")
	}

	spec := foot.Model
	if strings.HasSuffix(current, "/"+foot.Model) {
		spec = current
	}

	if p, id, ok := strings.Cut(spec, "/"); ok {
		return p, id
	}

	return "", foot.Model
}

// todoDone is "1 of 4".
func (s *session) todoDone(live corestate.Live) string {
	done := 0

	for _, t := range live.Tasks {
		if t.Status == todoCompleted || t.Status == todoDone {
			done++
		}
	}

	return strconv.Itoa(done) + " of " + strconv.Itoa(len(live.Tasks))
}

// boxKeys is the keys of what is open in the composer's place.
func (s *session) boxKeys(room int) string {
	switch {
	case s.floatingOpen(): // the dialog has its own key row; one row of keys at a time
		return ""
	case len(s.waitHints) > 0:
		return s.fitHints(s.waitHints, room, "choose", "select")
	case len(s.dockHints) > 0:
		return s.fitHints(s.dockHints, room, "choose", "toggle", "tabs")
	case s.workOpen:
		return s.workHintRow(room)
	default:
		return ""
	}
}

// minWhere is the room that the location keeps beside the work counts.
const minWhere = 10

// liftHints takes a docked component's key rows, those after its last blank row, for the top border.
func liftHints(lines []string) (body []string, keys []dialog.Hint) {
	last := len(lines) - 1
	for last >= 0 && strings.TrimSpace(ansi.Strip(lines[last])) != "" {
		last--
	}

	if last < 1 || last == len(lines)-1 {
		return lines, nil
	}

	pairs := make([]string, 0, len(lines)-last)
	for _, line := range lines[last+1:] {
		pairs = append(pairs, strings.TrimSpace(ansi.Strip(line)))
	}

	joined := strings.ReplaceAll(strings.Join(pairs, hintSep), " "+style.Bullet+" ", hintSep)
	if !strings.Contains(joined, hintSep) {
		return lines, nil
	}

	for pair := range strings.SplitSeq(joined, hintSep) {
		key, desc, _ := strings.Cut(pair, " ")
		keys = append(keys, dialog.Hint{Key: key, Desc: desc})
	}

	return lines[:last], keys
}

// hintSep parts the keys of a component's key row.
const hintSep = " " + style.DetailSeparator + " "

// boxDocked is a docked component as the box layout draws it: its keys move to the top border.
func (s *session) boxDocked(o fe.Overlay) fe.Overlay {
	o.Lines, s.dockHints = liftHints(o.Lines)

	return o
}

// floatingOpen reports a dialog floating over the chat.
//
//nolint:cyclop // one branch per page of the floating card
func (s *session) floatingOpen() bool {
	if s.viewerOpen() || s.choose.open || s.localSettings {
		return true
	}

	for _, e := range s.dock {
		if n, ok := e.node.(fe.Selector); ok && dialog.IsPermission(n) {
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

// boxDockLines is a docked component in the composer's box, with its title on the border.
func (s *session) boxDockLines(o fe.Overlay, width int) dialog.Block {
	block := dialog.Docked(s.colors.raised, o, max(0, width-boxBorders))
	title, _ := dialog.LiftedTitle(o.Lines)

	body := block.Lines
	for len(body) > 0 && strings.TrimSpace(ansi.Strip(body[len(body)-1])) == "" {
		body = body[:len(body)-1]
	}

	block.Lines = s.boxAround(append(slices.Clone(body), ""), title, width)

	return block
}

// boxAround draws rows in the composer's box, width cells wide, with the status row under it.
func (s *session) boxAround(rows []string, title string, width int) []string {
	foot := s.currentFooter()
	lines := make([]string, 0, len(rows)+boxBorders+s.statusRows())
	lines = append(lines, s.boxTop(width, title))

	for _, row := range rows {
		lines = append(lines, s.boxed(row, width))
	}

	lines = append(lines, s.boxControls(foot, layout.Rect{W: width}, false))
	if s.statusRows() > 0 {
		lines = append(lines, s.boxStatus(foot, layout.Rect{W: width}, false))
	}

	return lines
}
