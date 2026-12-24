package frontend

// The model, its effort and the context on the composer's lower border.

import (
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/corestate"
	"github.com/8-six/piglin/frontend/modelpicker"
	"github.com/8-six/piglin/frontend/style"
)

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
