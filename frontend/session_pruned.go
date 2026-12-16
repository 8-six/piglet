package frontend

import (
	"strconv"

	"github.com/8-six/pig-crush/frontend/keybinds"
	"github.com/8-six/pig-crush/frontend/prune"
)

// syncPruned gives the Pruned overlay the calls of the live file's prune report.
func (s *session) syncPruned() {
	s.pruned.Calls = nil
	if d := s.live.state.Prune; d != nil {
		s.pruned.Calls = d.Pruned
	}
}

// openPruned shows the Pruned overlay.
func (s *session) openPruned() {
	s.syncPruned()
	s.pruned.Open()
	s.viewer = viewerPruned
	s.clearHover()
	s.mouse.clearSelection()
}

// prunedInput handles a key while the Pruned overlay is open and reports whether it took it. A restore closes the
// overlay and sends crush-cache-aware-prune's silent /prune restore, because only the extension changes what requests
// carry.
func (s *session) prunedInput(input string) bool {
	if keybinds.OpensPruned(input) {
		s.closeViewerAndOverlay()
		_ = s.paint() // a failed repaint is retried by the next one

		return true
	}

	act, taken := s.pruned.Key(input)
	if !taken {
		return false
	}

	switch act { //nolint:exhaustive // None does nothing
	case prune.Close:
		s.closeViewerAndOverlay()
	case prune.Bring:
		s.bringBack()
	default: // None
	}

	s.mouse.clearSelection()
	_ = s.paint() // a failed repaint is retried by the next one

	return true
}

// prunedClick restores the clicked call.
func (s *session) prunedClick(at mousePoint) bool {
	index, err := strconv.Atoi(s.hotName(at, kindRow))
	if err != nil || !s.pruned.Click(index) {
		return false
	}

	s.bringBack()

	return true
}

// bringBack closes the overlay and asks crush-cache-aware-prune to restore the focused call.
func (s *session) bringBack() {
	id := s.pruned.Target()
	s.closeViewerAndOverlay()

	if id != "" {
		s.sendCommand("/prune restore " + id)
	}
}
