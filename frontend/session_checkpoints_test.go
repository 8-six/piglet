package frontend

import (
	"testing"
)

func TestCheckpointsKeyOpensAndClosesTheOverlay(t *testing.T) {
	s := &session{columns: 120, rows: 40}

	if !s.shortcut("\x1b[107;6u") || s.viewer != viewerCheckpoints {
		t.Fatalf("the checkpoints key opened viewer %v", s.viewer)
	}

	if !s.viewerInput("\x1b[107;6u") || s.viewer != viewerNone {
		t.Fatalf("the checkpoints key again left viewer %v open", s.viewer)
	}
}

func TestCheckpointsEscapeCloses(t *testing.T) {
	s := &session{columns: 120, rows: 40}
	s.openCheckpoints()

	if !s.viewerInput("\x1b") || s.viewer != viewerNone {
		t.Fatalf("esc left viewer %v open", s.viewer)
	}
}

func TestCheckpointsClickOutsideCloses(t *testing.T) {
	s := &session{columns: 120, rows: 40}
	s.openCheckpoints()

	if !s.viewerClick(pane{id: paneID{kind: paneChat}}, mousePoint{Row: 1, Col: 1}) || s.viewer != viewerNone {
		t.Fatalf("a click outside left viewer %v open", s.viewer)
	}
}
