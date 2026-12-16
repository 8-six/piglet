package frontend

// openReport shows one of the report viewers (/tools, /cost, /prompts) from the live file's data.
func (s *session) openReport(title string) {
	s.refreshLive()
	s.syncReport()
	s.reportView.Open(title)
	s.viewer = viewerReport
	s.clearHover()
	s.mouse.clearSelection()
}

// syncReport gives the report viewer the live file's data.
func (s *session) syncReport() {
	s.reportView.Tools = s.live.state.Tools
	s.reportView.Cost = s.live.state.Cost
	s.reportView.Prompt = s.live.state.SystemPrompt
}

// reportInput handles a key while a report viewer is open and reports whether it took it. A closing key passes on to
// PiG when the viewer stands in for an extension report, so the overlay underneath closes with it.
func (s *session) reportInput(input string) bool {
	closes, taken := s.reportView.Key(input)
	if !taken {
		return false
	}

	if closes {
		hidden := s.hidesReport(s.reportOverlay)
		s.closeViewer()
		s.mouse.clearSelection()
		_ = s.paint() // a failed repaint is retried by the next one

		return !hidden
	}

	s.mouse.clearSelection()
	_ = s.paint() // a failed repaint is retried by the next one

	return true
}
