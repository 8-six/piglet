package frontend

import (
	"testing"
)

func TestQuotaKeyOpensAndClosesTheOverlay(t *testing.T) {
	s := &session{columns: 120, rows: 40}

	if !s.shortcut("\x1b[117;6u") || s.viewer != viewerQuota {
		t.Fatalf("the quota key opened viewer %v", s.viewer)
	}

	if !s.viewerInput("\x1b[117;6u") || s.viewer != viewerNone {
		t.Fatalf("the quota key again left viewer %v open", s.viewer)
	}
}

func TestQuotaEscapeCloses(t *testing.T) {
	s := &session{columns: 120, rows: 40}
	s.openQuota()

	if !s.viewerInput("\x1b") || s.viewer != viewerNone {
		t.Fatalf("esc left viewer %v open", s.viewer)
	}
}

func TestQuotaClickOutsideCloses(t *testing.T) {
	s := &session{columns: 120, rows: 40}
	s.openQuota()

	if !s.viewerClick(pane{id: paneID{kind: paneChat}}, mousePoint{Row: 1, Col: 1}) || s.viewer != viewerNone {
		t.Fatalf("a click outside left viewer %v open", s.viewer)
	}
}
