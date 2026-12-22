package frontend

import (
	"testing"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestComposerKey_SelectsCutsAndForgets(t *testing.T) {
	s, h := testSession(t)
	ed := fe.Editor{Text: "abc", Cursor: 3}

	if s.composerKey("x", ed) {
		t.Fatal("x was taken without a selection")
	}

	if !s.composerKey("\x1b[1;2D", ed) || !s.sel.active {
		t.Fatalf("shift+left: %+v", s.sel)
	}

	if from, to := s.sel.span("abc"); from != 2 || to != 3 {
		t.Errorf("span = %d-%d", from, to)
	}

	if !s.composerKey("\x18", ed) || h.edits[len(h.edits)-1].Text != "" || s.sel.active {
		t.Errorf("cut: %+v", h.edits)
	}

	s.sel = composerSel{active: true, text: "old", at: time.Now().Add(-2 * selectionTrust)}
	s.forgetSelection(ed)

	if s.sel.active {
		t.Error("a stale selection stayed")
	}
}
