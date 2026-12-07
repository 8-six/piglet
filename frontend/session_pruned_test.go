package frontend

import (
	"testing"

	"github.com/8-six/pig-crush/frontend/prune"
)

func TestPrunedKeyOpensAndEscCloses(t *testing.T) {
	s := &session{columns: 120, rows: 40}
	s.live.state.Prune = &prune.Data{Pruned: []prune.Call{{ID: "a", Tool: "read", Turn: 1}}}

	if !s.shortcut("\x1b[114;6u") || s.viewer != viewerPruned || s.pruned.Target() != "a" {
		t.Fatalf("ctrl+shift+r: viewer %v, target %q", s.viewer, s.pruned.Target())
	}

	if !s.viewerInput("\x1b") || s.viewer != viewerNone {
		t.Errorf("esc left viewer %v", s.viewer)
	}
}
