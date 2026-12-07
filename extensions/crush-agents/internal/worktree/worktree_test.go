package worktree_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/worktree"
)

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()

	//nolint:gosec // Tests supply the command and arguments.
	cmd := exec.CommandContext(context.Background(), args[0], args[1:]...)
	cmd.Dir = dir

	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t",
		"GIT_COMMITTER_EMAIL=t@t",
		"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=commit.gpgsign", "GIT_CONFIG_VALUE_0=false")

	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %v\n%s", args, err, out)
	}

	return strings.TrimSpace(string(out))
}

func write(t *testing.T, path, content string) {
	t.Helper()

	err := os.MkdirAll(filepath.Dir(path), 0o755) //nolint:gosec // Test fixtures retain normal directory permissions.
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(path, []byte(content), 0o644) //nolint:gosec // Test fixtures retain normal file permissions.
	if err != nil {
		t.Fatal(err)
	}
}

func newRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	run(t, repo, "git", "init", "-q", "-b", "main")
	write(t, filepath.Join(repo, "tracked.txt"), "v1\n")
	write(t, filepath.Join(repo, "gone.txt"), "x\n")
	write(t, filepath.Join(repo, "sub", "a.go"), "package a\n")
	write(t, filepath.Join(repo, ".gitignore"), "ignored/\n")
	run(t, repo, "git", "add", ".")
	run(t, repo, "git", "commit", "-q", "-m", "init")

	return repo
}

func TestCreateCopiesWorkingTree(t *testing.T) {
	repo := newRepo(t)
	write(t, filepath.Join(repo, "tracked.txt"), "v2 uncommitted\n")
	write(t, filepath.Join(repo, "new.txt"), "untracked\n")
	write(t, filepath.Join(repo, "ignored", "big.bin"), "ignored\n")

	err := os.Remove(filepath.Join(repo, "gone.txt"))
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()

	wt, err := worktree.Create(ctx, filepath.Join(repo, "sub"), "t1")
	if err != nil {
		t.Fatal(err)
	}

	if wt.Branch != "crush-agents/t1" || !strings.HasSuffix(wt.Dir, filepath.Join("t1", "sub")) {
		t.Fatalf("unexpected worktree %+v", wt)
	}

	if wt.Method == "" || wt.Method == "none" {
		t.Fatalf("no copy method recorded: %+v", wt)
	}

	t.Logf("populated %d files with %s", wt.Files, wt.Method)

	checkCopiedFiles(t, wt.Path)

	// The main checkout is untouched by work in the worktree.
	write(t, filepath.Join(wt.Path, "tracked.txt"), "agent edit\n")

	//nolint:gosec // The path is inside the test repository.
	if got, _ := os.ReadFile(filepath.Join(repo, "tracked.txt")); string(got) != "v2 uncommitted\n" {
		t.Errorf("main checkout changed: %q", got)
	}

	checkInspectionAndRemoval(t, repo, wt)
}

func checkInspectionAndRemoval(t *testing.T, repo string, wt *worktree.Worktree) {
	t.Helper()

	ctx := context.Background()

	changes, err := worktree.Inspect(ctx, wt)
	if err != nil || changes.Commits != 0 || changes.Uncommitted == 0 {
		t.Fatalf("Inspect = %+v, %v", changes, err)
	}

	list, err := worktree.List(ctx, repo)
	if err != nil || len(list) != 1 || list[0].ID != "t1" || list[0].Branch != wt.Branch {
		t.Fatalf("List = %+v, %v", list, err)
	}

	err = worktree.Remove(ctx, wt, true)
	if err != nil {
		t.Fatal(err)
	}

	_, err = os.Stat(wt.Path)
	if err == nil {
		t.Error("worktree not removed")
	}

	if strings.Contains(run(t, repo, "git", "branch"), "crush-agents/t1") {
		t.Error("empty branch not deleted")
	}
}

func checkCopiedFiles(t *testing.T, path string) {
	t.Helper()
	//nolint:gosec // The path is inside the test worktree.
	if got, _ := os.ReadFile(filepath.Join(path, "tracked.txt")); string(got) != "v2 uncommitted\n" {
		t.Errorf("tracked.txt = %q, want the uncommitted content", got)
	}

	_, err := os.Stat(filepath.Join(path, "new.txt"))
	if err != nil {
		t.Error("untracked file not copied")
	}

	_, err = os.Stat(filepath.Join(path, "ignored", "big.bin"))
	if err == nil {
		t.Error("ignored file was copied")
	}

	_, err = os.Stat(filepath.Join(path, "gone.txt"))
	if err == nil {
		t.Error("file deleted in the working tree reappeared")
	}

	status := run(t, path, "git", "status", "--porcelain")

	for _, want := range []string{"M tracked.txt", "D gone.txt", "?? new.txt"} {
		if !strings.Contains(status, want) {
			t.Errorf("worktree status lacks %q:\n%s", want, status)
		}
	}
}

func TestRemoveKeepsBranchWithCommits(t *testing.T) {
	repo := newRepo(t)
	ctx := context.Background()

	wt, err := worktree.Create(ctx, repo, "t2")
	if err != nil {
		t.Fatal(err)
	}

	write(t, filepath.Join(wt.Path, "work.txt"), "done\n")
	run(t, wt.Path, "git", "add", ".")
	run(t, wt.Path, "git", "commit", "-q", "-m", "agent work")

	err = worktree.Remove(ctx, wt, true)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(run(t, repo, "git", "branch"), "crush-agents/t2") {
		t.Error("branch with commits was deleted")
	}
}

func TestCreateOutsideRepo(t *testing.T) {
	_, err := worktree.Create(context.Background(), t.TempDir(), "x")
	if err == nil {
		t.Fatal("expected an error outside a repository")
	}
}
