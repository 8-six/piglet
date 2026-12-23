package frontend

import (
	"testing"

	"github.com/8-six/piglin/frontend/modelpicker"
)

func TestOverlayInput_KeepsEveryKeyFromPiG(t *testing.T) {
	s, _ := testSession(t)
	withEditor(s, "")

	for name, open := range map[string]func(){
		"commands": s.openCommands, "keybinds": s.openKeybinds, "agents": s.openAgents, "sessions": s.openSessions,
		"effort": func() { s.choose = chooser{open: true, kind: modelpicker.PickThinking} },
	} {
		for _, input := range []string{"\x04", "\x1b[Z", "\x0c", "\x1bw"} { // ctrl+d, shift+tab, ctrl+l, alt+w
			s.closeViewer()
			s.closeChooser()
			open()

			if !s.overlayInput(input) || !s.overlayOpen() {
				t.Errorf("%s: %q got through or closed it", name, input)
			}
		}

		if !s.overlayInput("\x03") || s.overlayOpen() {
			t.Errorf("%s: ctrl+c did not close it", name)
		}
	}
}

func TestOverlayInput_TheOpeningKeyCloses(t *testing.T) {
	s, _ := testSession(t)
	s.openCommands()

	if !s.overlayInput("\x10") || s.overlayOpen() {
		t.Error("ctrl+p left the commands open")
	}

	s.openKeybinds()

	if !s.overlayInput("?") || s.overlayOpen() {
		t.Error("? left the keybinds open")
	}
}

func TestOverlayInput_CopiesASelectionOnCtrlC(t *testing.T) {
	s, _ := testSession(t)
	s.openCommands()
	s.overlayInput("a")
	s.choose.filter.Anchor = 0

	if !s.overlayInput("\x03") || !s.overlayOpen() {
		t.Error("ctrl+c on a selection closed the overlay")
	}
}
