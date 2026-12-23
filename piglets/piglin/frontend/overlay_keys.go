package frontend

import (
	"github.com/8-six/piglin/frontend/keybinds"
	"github.com/8-six/piglin/frontend/keys"
	"github.com/8-six/piglin/frontend/modelpicker"
)

// overlayInput hands a key to the open viewer or the model overlay, whichever is open.
func (s *session) overlayInput(input string) bool {
	key, isKey := keys.Parse(input)
	isKey = isKey && !keys.IsTerminalReply(input)

	if isKey && !key.Release && (key.Char("c") && !s.overlaySelection() || s.reopens(input)) {
		if s.viewerOpen() {
			s.closeViewerAndOverlay()
		} else {
			s.closeChooser()
		}

		_ = s.paint() // a failed repaint is retried by the next one

		return true
	}

	handle := s.chooserInput
	if s.viewerOpen() {
		handle = s.viewerInput
	}

	taken := handle(input)

	return taken || isKey && s.overlayOpen() // a key the overlay has no use for must not reach PiG behind it
}

// overlaySelection reports whether the open overlay's field has text selected, which ctrl+c copies.
func (s *session) overlaySelection() bool {
	switch {
	case s.choose.open:
		return s.choose.filter.HasSelection()
	case s.viewer == viewerSessions && s.sessions.rename != nil:
		return s.sessions.rename.field.HasSelection()
	case s.viewer == viewerSessions:
		return s.sessions.filter.HasSelection()
	default:
		return false
	}
}

// reopens reports whether input is the key that opens the overlay that shows, which then closes it.
func (s *session) reopens(input string) bool {
	switch {
	case s.viewer == viewerKeys:
		return keybinds.Opens(input, true)
	case s.choose.open && s.choose.kind == palettePick:
		return keybinds.OpensCommands(input)
	case s.choose.open && s.choose.kind == modelpicker.PickModel:
		return keybinds.OpensModel(input)
	default:
		return false
	}
}
