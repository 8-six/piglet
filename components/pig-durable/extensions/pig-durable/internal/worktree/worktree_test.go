package worktree

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// emptyRepo is a repository with no commit, isolated from the machine's Git settings.
func emptyRepo(t *testing.T) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)

	for _, name := range []string{"GIT_AUTHOR", "GIT_COMMITTER"} {
		t.Setenv(name+"_NAME", "t")
		t.Setenv(name+"_EMAIL", "t@example.invalid")
	}

	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	runGit(t, dir, "init", "-q")

	return dir
}

// gitRepo is an [emptyRepo] with one committed file.
func gitRepo(t *testing.T) string {
	t.Helper()

	dir := emptyRepo(t)
	writeFile(t, filepath.Join(dir, "sub", "a.txt"), "one\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-qm", "first")

	return dir
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()

	//nolint:gosec // the arguments are written by the tests
	out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %s", args, out)
	}
}

func writeFile(t *testing.T, path, data string) {
	t.Helper()

	err := os.MkdirAll(filepath.Dir(path), 0o750)
	if err == nil {
		err = os.WriteFile(path, []byte(data), 0o600)
	}

	if err != nil {
		t.Fatal(err)
	}
}

func TestCreate_CopiesTheWorkingTreeAndListsIt(t *testing.T) {
	repo := gitRepo(t)
	writeFile(t, filepath.Join(repo, "new.txt"), "untracked\n")
	writeFile(t, filepath.Join(repo, "sub", "a.txt"), "edited\n")

	ctx := context.Background()

	wt, err := Create(ctx, filepath.Join(repo, "sub"), "w1")
	if err != nil {
		t.Fatal(err)
	}

	if wt.Branch != BranchPrefix+"w1" || wt.Files != 2 || wt.Dir != filepath.Join(wt.Path, "sub") {
		t.Errorf("worktree = %+v", wt)
	}

	assertFile(t, filepath.Join(wt.Path, "sub", "a.txt"), "edited\n")
	assertFile(t, filepath.Join(wt.Path, "new.txt"), "untracked\n")

	list, err := List(ctx, repo)
	if err != nil || len(list) != 1 || list[0].ID != "w1" || list[0].Base != wt.Base {
		t.Errorf("list = %+v, %v", list, err)
	}

	err = Remove(ctx, wt, true)
	if err != nil {
		t.Fatal(err)
	}

	left, err := git(ctx, repo, "branch", "--list", wt.Branch)
	if err != nil || left != "" {
		t.Errorf("branch = %q, %v", left, err)
	}
}

func assertFile(t *testing.T, path, want string) {
	t.Helper()

	data, err := os.ReadFile(path) //nolint:gosec // a test path
	if err != nil || string(data) != want {
		t.Errorf("%s = %q, %v", path, data, err)
	}
}

func TestCreate_NeedsACommit(t *testing.T) {
	_, err := Create(t.Context(), emptyRepo(t), "w")
	if !errors.Is(err, errNoCommit) {
		t.Errorf("err = %v", err)
	}

	_, err = Create(t.Context(), t.TempDir(), "w")
	if err == nil {
		t.Error("a plain directory was accepted")
	}
}
