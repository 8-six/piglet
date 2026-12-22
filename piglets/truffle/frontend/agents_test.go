package frontend

import (
	"testing"

	"github.com/8-six/truffle/frontend/agents"
)

func TestAgentsViewer_OpensAndCloses(t *testing.T) {
	s, _ := testSession(t)
	s.live.state.Agents = &agents.Data{}
	s.openAgents()

	if s.viewer != viewerAgents || s.agents.Now.IsZero() {
		t.Fatalf("viewer = %d", s.viewer)
	}

	if !s.agentsInput("\x1b") || s.viewerOpen() {
		t.Error("esc did not close")
	}

	if s.agentsClick(mousePoint{}) || s.agentsInput("\x03") {
		t.Error("a click off the rows or ctrl+c was taken")
	}
}
