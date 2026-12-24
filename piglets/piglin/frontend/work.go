package frontend

// The work card lists subagents, jobs and to-dos in place of the composer.

import (
	"strconv"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/corestate"
	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/editor"
	"github.com/8-six/piglin/frontend/layout"
	"github.com/8-six/piglin/frontend/modelpicker"
	"github.com/8-six/piglin/frontend/style"
)

const kindWork = "work" // the counts on the box's bottom border

// boxModel paints the model, reasoning effort and context controls of the status row. When they do not fit in room,
// whole parts go: the effort, the provider's name, the context's token counts, then the
// model's name once too little of it would show.
func (s *session) boxModel(foot fe.Footer, room int) []boxChip {
	var chips []boxChip

	for drop := range 4 { // nothing, then one more part each time
		chips = s.modelChips(foot, drop < 1, drop < 2, drop < 3) //nolint:mnd // the order the parts go in
		if ansi.StringWidth(chipText(chips)) <= room {
			return chips
		}
	}

	if last := len(chips) - 1; last > 0 && room < leastModelRoom {
		chips = chips[last:]
		chips[0].gap = ""
	}

	return chips
}

// leastModelRoom is the room in which a cut model name still says which model it is, beside the context's percentage.
const leastModelRoom = 15

// modelChips are the controls with the parts asked for.
//
//nolint:revive // each flag is a part of the row
func (s *session) modelChips(foot fe.Footer, effort, named, counts bool) []boxChip {
	p := s.palette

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

	if m := corestate.Meter(p, foot, s.live.view(), 0, false); m != "" {
		if !counts {
			m, _, _ = strings.Cut(m, " ")
		}

		id := hotID(kindContext, contextTarget)
		if s.hot.Hovered(id) {
			m = p.Hovered(style.TextMuted, ansi.Strip(m))
		}

		chip := boxChip{id: id, text: m}
		if len(parts) > 0 {
			chip.gap = boxChipSep
		}

		parts = append(parts, chip)
	}

	return parts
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

// boxHeading is the row above the composer: the title of what is docked, the location, and keys or statuses.
func (s *session) boxHeading(foot fe.Footer, width int, title string) string {
	room := max(0, width-boxLabelRoom)
	detailRoom := room - room/2 //nolint:mnd // reserve at least half for the location

	if s.showsKeys() { // the keys of an open page matter more than the location
		detailRoom = max(0, room-ansi.StringWidth(title))
	}

	right := ansi.Truncate(s.boxDetail(foot, detailRoom), detailRoom, style.Ellipsis)
	room -= ansi.StringWidth(right)

	left := title

	if title != "" {
		left += boxChipSep
	}

	where := corestate.Where(s.palette, foot, s.live.view(), max(0, room-ansi.StringWidth(left)))

	// Beside the keys, the location shows whole or not at all.
	cut := s.showsKeys() && strings.Contains(where, style.Ellipsis)
	if where != "" && !cut && room-ansi.StringWidth(left) >= minWhere {
		left += where
	} else {
		left = title
	}

	left = ansi.Truncate(left, room, style.Ellipsis)

	return boxRow(width, left, right)
}

// boxDetail is the keys of the open page, or the extensions' statuses.
func (s *session) boxDetail(foot fe.Footer, room int) string {
	switch {
	case s.floatingOpen(): // the dialog has its own key row; one row of keys at a time
		return ""
	case len(s.waitHints) > 0:
		return s.fitHints(s.waitHints, room, "choose", "select")
	case len(s.dockHints) > 0:
		return s.fitHints(s.dockHints, room, "choose", "toggle", "tabs")
	case s.workOpen:
		return s.workHintRow(room)
	case s.live.cfg.ShowStatuses():
		return editor.StatusRow(s.palette, room, mixStatuses(foot.ExtensionStatuses))
	default:
		return ""
	}
}

// minWhere is the least room that says where the session is; a path cut shorter says nothing.
const minWhere = 10

// showsKeys reports that the row above the composer shows the keys of a question, a docked component or a work page.
func (s *session) showsKeys() bool {
	return !s.floatingOpen() && (len(s.waitHints) > 0 || len(s.dockHints) > 0 || s.workOpen)
}

// liftHints moves a docked component's key rows, those after its last blank row, to the row above it.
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

// boxDocked is a docked component as the box layout draws it: its keys move to the row above it.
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

// boxDockLines is a docked component between the rows of the composer it replaces, with its title in the upper one.
func (s *session) boxDockLines(o fe.Overlay, width int) dialog.Block {
	block := dialog.Docked(s.raised, s.colors.raised, o, width)
	foot := s.currentFooter()

	left := ""
	if t, ok := dialog.LiftedTitle(o.Lines); ok {
		left = s.palette.Bold(style.AccentText, t)
	}

	body := block.Lines
	for len(body) > 0 && strings.TrimSpace(ansi.Strip(body[len(body)-1])) == "" {
		body = body[:len(body)-1]
	}

	lines := make([]string, 0, len(body)+3) //nolint:mnd // the two rows and the blank one
	lines = append(lines, s.boxHeading(foot, width, left))
	lines = append(lines, body...)
	lines = append(lines, s.raised.Panel(style.Overlay, "", width))
	lines = append(lines, s.boxControls(foot, layout.Rect{W: width}, false))
	block.Lines = lines

	return block
}
