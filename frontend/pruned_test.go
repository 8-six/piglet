package frontend

import (
	"slices"
	"testing"

	"github.com/8-six/truffle/frontend/prune"
)

func TestPrunedViewer_BringsACallBack(t *testing.T) {
	s, h := testSession(t)
	withEditor(s, "")

	s.openPruned()
	s.pruned.Calls = []prune.Call{{ID: "c1", Tool: "read"}}
	s.bringBack()

	if s.viewerOpen() || !slices.Equal(h.sent, []string{"/prune restore c1"}) {
		t.Errorf("sent = %q", h.sent)
	}

	s.openPruned()

	if !s.prunedInput("\x1b") || s.viewerOpen() || s.prunedClick(mousePoint{}) {
		t.Error("esc did not close")
	}
}
