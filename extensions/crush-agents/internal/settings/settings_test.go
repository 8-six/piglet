package settings

import "testing"

func TestDefaultSwitches(t *testing.T) {
	s := Defaults()
	if !s.WorktreesEnabled() || !s.BackgroundByDefault() {
		t.Fatal("worktrees and background runs should be enabled by default")
	}

	disabled := false
	s.Worktrees.Enabled = &disabled
	s.Subagents.Background = &disabled

	if s.WorktreesEnabled() || s.BackgroundByDefault() {
		t.Fatal("explicitly disabled options should stay disabled")
	}
}
