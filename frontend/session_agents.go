package frontend

import (
	"strconv"
	"time"

	"github.com/8-six/pig-crush/frontend/agents"
	"github.com/8-six/pig-crush/frontend/keybinds"
)

// agentsTarget names the hot target of the sidebar's agents rows.
const agentsTarget = "agents"

// syncAgents gives the overlay the live file's report and the clock its times are counted against.
func (s *session) syncAgents() {
	if d := s.live.state.Agents; d != nil {
		s.agents.Data = *d
	} else {
		s.agents.Data = agents.Data{}
	}

	s.agents.Now = time.Now()
}

// openAgents shows the Agents overlay.
func (s *session) openAgents() {
	s.syncAgents()
	s.agents.Open()
	s.viewer = viewerAgents
	s.clearHover()
	s.mouse.clearSelection()
}

// agentsInput handles a key while the Agents overlay is open and reports whether it took it. Switching the mode and
// stopping a run close the overlay and send the silent commands of crush-agents: the overlay cannot act, and an
// extension can be asked only through a command.
func (s *session) agentsInput(input string) bool {
	if keybinds.OpensAgents(input) {
		s.closeViewerAndOverlay()
		_ = s.paint() // a failed repaint is retried by the next one

		return true
	}

	act, taken := s.agents.Key(input)
	if !taken {
		return false
	}

	command := ""

	switch act { //nolint:exhaustive // None does nothing
	case agents.Close:
		s.closeViewerAndOverlay()
	case agents.SwitchMode:
		command = "/agent " + s.agents.Target()
	case agents.StopRun:
		command = "/agent-stop " + s.agents.Target()
	default: // None, and a key that acts on nothing
	}

	if command != "" {
		s.closeViewerAndOverlay()
		s.sendCommand(command)
	}

	s.mouse.clearSelection()
	_ = s.paint() // a failed repaint is retried by the next one

	return true
}

// agentsClick opens the page of the clicked row.
func (s *session) agentsClick(at mousePoint) bool {
	index, err := strconv.Atoi(s.hotName(at, kindRow))
	if err != nil || s.agents.Detailed() {
		return false
	}

	s.agents.Click(index)

	return true
}
