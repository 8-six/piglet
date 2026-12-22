package agents

import "testing"

func TestAgents_CycleWalksThePrimaryModes(t *testing.T) {
	s := serve(t)
	seen := map[string]bool{}

	for range len(s.a.catalogNow().Primaries()) + 1 {
		if failure := s.Command(SwitchCommand, ""); failure != "" {
			t.Fatal(failure)
		}

		seen[s.a.primary.CurrentName()] = true
	}

	if !seen["default"] || len(seen) < 2 {
		t.Errorf("modes = %v", seen)
	}
}
