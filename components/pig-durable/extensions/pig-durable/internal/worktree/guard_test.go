package worktree

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestDirty_CountsOnlyWorkDoneInTheWorktree(t *testing.T) {
	ctx, repo := context.Background(), t.TempDir()

	for _, args := range [][]string{
		{"init", "-q"}, {"-c", "user.email=a@b", "-c", "user.name=a", "commit", "-q", "--allow-empty", "-m", "x"},
	} {
		//nolint:gosec // fixed args
		out, err := exec.CommandContext(ctx, "git", append([]string{"-C", repo}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
	}

	writeFile(t, filepath.Join(repo, "parent.txt"), "uncommitted in the parent")

	wt, err := Create(ctx, repo, "one")
	if err != nil {
		t.Fatal(err)
	}

	if isDirty(ctx, t, wt) {
		t.Fatal("a new worktree is dirty")
	}

	writeFile(t, filepath.Join(wt.Path, "work.txt"), "the subagent's work")

	if !isDirty(ctx, t, wt) {
		t.Fatal("the subagent's work went unseen")
	}

	listed, err := List(ctx, repo)
	if err != nil || len(listed) != 1 || listed[0].Lock == "" || InUse(listed[0]) {
		t.Fatalf("list = %+v, %v; want one worktree locked by this process", listed, err)
	}

	err = Remove(ctx, wt, true)
	if err != nil {
		t.Fatal(err)
	}
}

func isDirty(ctx context.Context, t *testing.T, wt *Worktree) bool {
	t.Helper()

	got, err := Dirty(ctx, wt)
	if err != nil {
		t.Fatal(err)
	}

	return got
}
