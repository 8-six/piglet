package git

import (
	"os"
	"testing"
)

func TestParse_CountsTheChanges(t *testing.T) {
	t.Parallel()

	got := Parse("# branch.ab +2 -1\n# stash 3\n1 M. a\n2 .M b\nu UU c\n? d\n")
	want := Status{Ahead: 2, Behind: 1, Stashes: 3, Staged: 1, Unstaged: 1, Conflicts: 1, Untracked: 1}

	if got != want {
		t.Errorf("status = %+v", got)
	}
}

func TestOperation_NamesWhatIsInProgress(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if Operation(dir) != "" {
		t.Error("a clean repository has no operation")
	}

	err := os.WriteFile(dir+"/MERGE_HEAD", nil, 0o600)
	if err != nil || Operation(dir) != "merge" {
		t.Errorf("operation = %q, %v", Operation(dir), err)
	}
}
