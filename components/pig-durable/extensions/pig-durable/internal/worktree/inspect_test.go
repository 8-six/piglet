package worktree

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestInspect_CountsCommitsAndChangesAndKeepsTheBranch(t *testing.T) {
	repo := gitRepo(t)

	wt, err := Create(t.Context(), repo, "w2")
	if err != nil {
		t.Fatal(err)
	}

	writeFile(t, filepath.Join(wt.Path, "b.txt"), "b")
	runGit(t, wt.Path, "add", "-A")
	runGit(t, wt.Path, "commit", "-qm", "second")
	writeFile(t, filepath.Join(wt.Path, "c.txt"), "c")

	changes, err := Inspect(t.Context(), wt)
	if err != nil || changes.Commits != 1 || changes.Uncommitted != 1 {
		t.Fatalf("changes = %+v, %v", changes, err)
	}

	if got := changes.Summary(wt); !strings.Contains(got, "1 commit(s), 1 uncommitted") {
		t.Errorf("summary = %q", got)
	}

	err = Remove(t.Context(), wt, true)
	if err != nil {
		t.Fatal(err)
	}

	left, err := git(t.Context(), repo, "branch", "--list", wt.Branch)
	if err != nil || left == "" {
		t.Errorf("a branch with commits was deleted: %v", err)
	}
}

func TestGitError_NamesTheFirstLine(t *testing.T) {
	_, err := git(t.Context(), t.TempDir(), "nonsense")
	if err == nil || !strings.HasPrefix(err.Error(), "git nonsense: ") || strings.Contains(err.Error(), "\n") {
		t.Errorf("err = %v", err)
	}

	if firstLine(" ", "f") != "f" || short("0123456789ab") != "0123456789" || describe(nil) != "none" {
		t.Error("helpers are wrong")
	}

	if describe(map[string]int{"symlink": 1, "reflink": 1, "copy": 2}) != "copy+reflink" {
		t.Error("methods are not listed in order")
	}
}
