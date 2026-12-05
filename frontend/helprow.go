package frontend

import (
	"strings"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/editor"
	"github.com/8-six/pig-crush/frontend/hot"
	"github.com/8-six/pig-crush/frontend/layout"
	"github.com/8-six/pig-crush/frontend/models"
	"github.com/8-six/pig-crush/frontend/style"
)

const (
	infoGap      = 2 // blank cells between the hints and the model on the right
	minModelName = 8 // the model name is cut down to this before the thinking level is dropped
	infoSep      = " · "
)

// helpRow is the row under the editor: hints on the left, the model and thinking level right-aligned and clickable.
// It registers the two clickable runs with the hot map at their screen cells.
func (s *session) helpRow(foot fe.Footer, area layout.Rect) string {
	statuses := foot.ExtensionStatuses
	if !s.live.cfg.ShowStatuses() {
		statuses = nil
	}

	model, thinking := modelLabel(foot.Model), thinkingLabel(foot.ThinkingLevel)
	if foot.Model == "" || foot.Model == "unknown" {
		model, thinking = "", ""
	}

	model, thinking = fitInfo(model, thinking, max(0, area.W-infoGap))

	right, modelCells, thinkingFrom := s.infoText(model, thinking)
	rightWidth := ansi.StringWidth(ansi.Strip(right))
	left := editor.HelpRow(s.palette, max(0, area.W-rightWidth-infoGap), statuses, s.editorState())
	pad := max(0, area.W-ansi.StringWidth(left)-rightWidth)
	start := area.X + area.W - rightWidth

	s.hot.Add(hot.Target{ID: models.PickModel, Row: area.Y, From: start, To: start + modelCells})

	if thinking != "" {
		s.hot.Add(hot.Target{ID: models.PickThinking, Row: area.Y, From: start + thinkingFrom, To: start + rightWidth})
	}

	return left + strings.Repeat(" ", pad) + right
}

// infoText paints "model · thinking" in the help style and returns the width of the model part and where the thinking
// part starts.
func (s *session) infoText(model, thinking string) (text string, modelCells, thinkingFrom int) {
	paint := func(id, label string) string {
		return s.hot.Paint(s.palette, id, style.FgMostSubtle, label)
	}

	text = paint(models.PickModel, model)
	modelCells = ansi.StringWidth(model)

	if thinking == "" {
		return text, modelCells, 0
	}

	sep := s.palette.Fg(style.Separator, strings.TrimSpace(infoSep))
	text += " " + sep + " " + paint(models.PickThinking, thinking)

	return text, modelCells, modelCells + ansi.StringWidth(infoSep)
}

// fitInfo shortens the model name, and drops the thinking level once the name would go under minModelName, so that
// "model · thinking" fits width cells.
func fitInfo(model, thinking string, width int) (fitted, level string) {
	if model == "" {
		return "", ""
	}

	if thinking != "" && width-ansi.StringWidth(infoSep+thinking) < min(minModelName, ansi.StringWidth(model)) {
		thinking = ""
	}

	room := width
	if thinking != "" {
		room -= ansi.StringWidth(infoSep + thinking)
	}

	return ansi.Truncate(model, max(0, room), style.Ellipsis), thinking
}

// modelLabel is the model id without its provider path: "moonshotai/kimi-k2.7-code:floor" shows as
// "kimi-k2.7-code:floor".
func modelLabel(id string) string {
	return id[strings.LastIndex(id, "/")+1:]
}

// thinkingLabel is the level as the help row shows it: "" for a model that cannot reason, "thinking off" when off.
func thinkingLabel(level string) string {
	switch level {
	case "":
		return ""
	case "off":
		return "thinking off"
	default:
		return level
	}
}
