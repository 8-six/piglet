package engine

import "testing"

func TestStateCommand(t *testing.T) {
	s := NewState()

	err := s.Command("off")
	if err != nil || s.StatusText() != "prune off" {
		t.Fatal("off did not pause pruning", err)
	}

	err = s.Command("on")
	if err != nil || s.StatusText() == "prune off" {
		t.Fatal("on did not resume pruning", err)
	}

	if s.Command("unknown") == nil {
		t.Fatal("unknown command accepted")
	}
}
