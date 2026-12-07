package worktree

import (
	"strings"
	"testing"
)

func TestChangesSummary(t *testing.T) {
	wt := &Worktree{Path: "/tmp/w", Branch: "branch", Base: "1234567890abcdef"}

	s := (Changes{Commits: 2, Uncommitted: 3}).Summary(wt)
	for _, want := range []string{"1234567890", "2 commit(s)", "3 uncommitted change(s)"} {
		if !strings.Contains(s, want) {
			t.Errorf("summary %q lacks %q", s, want)
		}
	}
}
