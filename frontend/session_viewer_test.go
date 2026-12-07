package frontend

import "testing"

func TestOneViewerAtATime(t *testing.T) {
	s := &session{columns: 120, rows: 40}
	s.openQuota()
	s.openKeybinds()

	if s.viewer != viewerKeys {
		t.Fatalf("viewer = %v, want the keybinds replacing the quota", s.viewer)
	}

	if !s.viewerOpen() || !s.closeViewer() || s.viewerOpen() {
		t.Fatal("closeViewer did not report and close the open viewer")
	}

	if s.closeViewer() {
		t.Error("closeViewer reported a viewer while none was open")
	}
}

func TestKeybindsViewerClosesOnEscape(t *testing.T) {
	s := &session{columns: 120, rows: 40}
	s.openKeybinds()

	if !s.viewerInput("\x1b") || s.viewer != viewerNone {
		t.Fatalf("esc left viewer %v", s.viewer)
	}
}

func TestPutViewerDrawsOnlyWhileOneIsOpen(t *testing.T) {
	s := &session{columns: 80, rows: 24}
	grid := make([][]segment, s.rows)

	if s.putViewer(grid) {
		t.Fatal("drew a viewer while none was open")
	}

	s.openKeybinds()

	if !s.putViewer(grid) {
		t.Fatal("the keybinds viewer was not drawn")
	}
}
