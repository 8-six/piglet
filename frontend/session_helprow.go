package frontend

import (
	"strings"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/editor"
	"github.com/8-six/pig-crush/frontend/layout"
	"github.com/8-six/pig-crush/frontend/modelpicker"
	"github.com/8-six/pig-crush/frontend/quota"
	"github.com/8-six/pig-crush/frontend/style"
)

// helpRow is the row under the editor: hints on the left, the model and thinking level right-aligned and clickable. It
// registers the two clickable runs with the hot map at their screen cells.
func (s *session) helpRow(foot fe.Footer, area layout.Rect) string {
	statuses := foot.ExtensionStatuses
	if !s.live.cfg.ShowStatuses() {
		statuses = nil
	}

	model, provider := s.helpModel(foot.Model)
	thinking := helpThinkingLabel(foot.ThinkingLevel)

	if foot.Model == "" || foot.Model == "unknown" {
		model, thinking = "", ""
	}

	chips := s.helpChips(foot, area.W)

	chipCells := 0
	for _, c := range chips {
		chipCells += ansi.StringWidth(c.text) + ansi.StringWidth(helpInfoSep)
	}

	room := max(0, area.W-helpInfoGap-chipCells)
	if provider != "" && ansi.StringWidth(provider+helpInfoSep+model+helpInfoSep+thinking) <= room {
		model = provider + helpInfoSep + model
	}

	model, thinking = helpFit(model, thinking, room)

	right, modelCells, thinkingFrom := s.infoText(model, thinking)
	rightWidth := ansi.StringWidth(ansi.Strip(right)) + chipCells
	left := editor.HelpRow(s.palette, max(0, area.W-rightWidth-helpInfoGap), statuses, s.editorState())
	pad := max(0, area.W-ansi.StringWidth(left)-rightWidth)
	start := area.X + area.W - rightWidth

	lead := make([]string, 0, len(chips)*chipParts)

	for _, c := range chips {
		cells := ansi.StringWidth(c.text)

		s.hot.Add(hotTarget{ID: c.id, Row: area.Y, From: start, To: start + cells})

		painted := s.hot.Paint(s.palette, c.id, c.token, c.text)
		if c.id == hotID(kindQuota, quotaTarget) {
			painted = s.paintQuotaChip(s.live.view().Quota, c.id, time.Now())
		}

		lead = append(lead, painted, s.palette.Fg(style.Separator, helpInfoSep))

		start += cells + ansi.StringWidth(helpInfoSep)
	}

	right = strings.Join(lead, "") + right

	s.hot.Add(hotTarget{ID: modelpicker.PickModel, Row: area.Y, From: start, To: start + modelCells})

	if thinking != "" {
		end := start + rightWidth - chipCells

		s.hot.Add(hotTarget{ID: modelpicker.PickThinking, Row: area.Y, From: start + thinkingFrom, To: end})
	}

	return left + strings.Repeat(" ", pad) + right
}

// helpModel is the display name of the model id and its provider's name, read from the model list; the bare id when the
// list does not have it.
func (s *session) helpModel(id string) (name, provider string) {
	model := helpModelLabel(id)

	list := s.chooseList()
	for _, m := range list.Available {
		if m.Spec() == id || m.Spec() == list.Current && model == m.ID {
			provider = m.ProviderName
			if provider == "" {
				provider = m.Provider
			}

			return m.Title(), provider
		}
	}

	return model, ""
}

// chipParts is the pieces a chip adds to the row: its text and the separator after it.
const chipParts = 2

// helpChip is one clickable run left of the model in the help row.
type helpChip struct {
	id, text string
	token    style.Token
}

// helpChips are the runs the hidden sidebar would have shown: the plan usage, then the context. They take at most half
// of the row, the plan usage going first, so the hints and the model keep their room at 80 columns.
func (s *session) helpChips(foot fe.Footer, width int) []helpChip {
	var chips []helpChip

	if q := s.live.view().Quota; q.Usable() {
		text := helpQuotaChip(q, s.chipClock(time.Now()))
		chips = append(chips, helpChip{hotID(kindQuota, quotaTarget), text, style.FgMostSubtle})
	}

	if text := helpContextChip(foot.ContextUsage); s.compact && text != "" {
		chips = append(chips, helpChip{hotID(kindContext, contextTarget), text, style.FgMostSubtle})
	}

	cells := func() (total int) {
		for _, c := range chips {
			total += ansi.StringWidth(c.text + helpInfoSep)
		}

		return total
	}

	for len(chips) > 0 && cells() > width/2 {
		chips = chips[1:]
	}

	return chips
}

// infoText paints "model · thinking" in the help style, the hovered part in the base colour, and returns the width of
// the model part and where the thinking part starts.
func (s *session) infoText(model, thinking string) (text string, modelCells, thinkingFrom int) {
	paint := func(id, label string) string {
		if s.hot.Hovered(id) {
			return s.palette.Fg(style.FgBase, label)
		}

		return s.palette.Fg(style.FgMostSubtle, label)
	}

	text = paint(modelpicker.PickModel, model)
	modelCells = ansi.StringWidth(model)

	if thinking == "" {
		return text, modelCells, 0
	}

	sep := s.palette.Fg(style.Separator, strings.TrimSpace(helpInfoSep))
	text += " " + sep + " " + paint(modelpicker.PickThinking, thinking)

	return text, modelCells, modelCells + ansi.StringWidth(helpInfoSep)
}

// paintQuotaChip paints the quota chip: every window dim, except the one nearest its limit, which takes the warning
// colour of its threshold when the settings allow it. The whole chip is one hover target.
func (s *session) paintQuotaChip(q *quota.Data, id string, now time.Time) string {
	windows := helpQuotaWindows(q, s.chipClock(now))
	if windows == nil {
		return ""
	}

	nearest := helpNearest(q)
	parts := make([]string, 0, len(windows))

	for i, text := range windows {
		token := style.FgMostSubtle
		if i == nearest && s.live.cfg.ChipColour() {
			token = helpWarnToken(q.Windows[i].Used, s.live.cfg.WarnAt(), s.live.cfg.CriticalAt())
		}

		parts = append(parts, s.hot.Paint(s.palette, id, token, text))
	}

	return strings.Join(parts, s.hot.Paint(s.palette, id, style.FgMostSubtle, helpQuotaSep))
}

// chipClock is the clock the quota chip counts reset times against: zero when the settings turn them off.
func (s *session) chipClock(now time.Time) time.Time {
	if !s.live.cfg.ChipResets() {
		return time.Time{}
	}

	return now
}
