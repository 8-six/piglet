package frontend

import (
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/modelpicker"
)

// commandActions carries out the commands of the ctrl+p list that act in the frontend, by command ID. A command missing
// here is a slash command for PiG (its Send).
func commandActions() map[string]func(*session) {
	return map[string]func(*session){
		paletteModel:         func(s *session) { s.openChooser(modelpicker.PickModel) },
		paletteThinking:      func(s *session) { s.openChooser(modelpicker.PickThinking) },
		paletteNextModel:     func(s *session) { s.stepModel(1) },
		palettePreviousModel: func(s *session) { s.stepModel(-1) },
		paletteContext:       (*session).openContext,
		palettePruning:       (*session).openPruning,
		paletteQuota:         (*session).openQuota,
		palettePruned:        (*session).openPruned,
		paletteTodo:          (*session).openTodo,
		paletteSessions:      (*session).openSessions,
		paletteCheckpoints:   (*session).openCheckpoints,
		paletteAgents:        (*session).openAgents,
		paletteSettings:      (*session).openSettings,
		paletteKeybinds:      (*session).openKeybinds,
	}
}

// runCommand carries out the command with the id.
func (s *session) runCommand(id string) {
	if act, ok := commandActions()[id]; ok {
		act(s)

		return
	}

	if c, ok := paletteFind(id); ok && c.Send != "" {
		s.sendCommand(c.Send)
	}
}

// stepModel switches to the model step places after the current one.
func (s *session) stepModel(step int) {
	next, ok := s.chooseList().Neighbour(step)
	if !ok {
		s.showLevelToast("No other model to switch to", fe.ToastError)

		return
	}

	s.sendCommand(modelCommand + next.Value)
}

// sendCommand submits a slash command to PiG, or says why it cannot while PiG is not taking input.
func (s *session) sendCommand(text string) {
	if ed, ok := editorNode(s.dock); !ok || !ed.Sendable || s.env.Send == nil {
		s.showLevelToast("Cannot do that now: PiG is not taking input", fe.ToastError)

		return
	}

	s.env.Send(text)
}

// openCommands opens the commands overlay.
func (s *session) openCommands() {
	s.openChooser(palettePick)
	_ = s.paint() // a failed repaint is retried by the next one
}
