package frontend

import (
	"testing"
)

func TestAgentsKeyOpensAndClosesTheOverlay(t *testing.T) {
	s := &session{columns: 120, rows: 40}

	if !s.shortcut("\x1b[97;6u") || s.viewer != viewerAgents {
		t.Fatalf("the agents key opened viewer %v", s.viewer)
	}

	if !s.viewerInput("\x1b[97;6u") || s.viewer != viewerNone {
		t.Fatalf("the agents key again left viewer %v open", s.viewer)
	}
}

func TestAgentsEscapeCloses(t *testing.T) {
	s := &session{columns: 120, rows: 40}
	s.openAgents()

	if !s.viewerInput("\x1b") || s.viewer != viewerNone {
		t.Fatalf("esc left viewer %v open", s.viewer)
	}
}

func TestAgentsClickOutsideCloses(t *testing.T) {
	s := &session{columns: 120, rows: 40}
	s.openAgents()

	if !s.viewerClick(pane{id: paneID{kind: paneChat}}, mousePoint{Row: 1, Col: 1}) || s.viewer != viewerNone {
		t.Fatalf("a click outside left viewer %v open", s.viewer)
	}
}
