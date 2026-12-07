package crushagents

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-shared/hosttest"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/worktree"
)

func newRepo(t *testing.T) string {
	t.Helper()

	repo := t.TempDir()

	err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("a\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "."}, {"commit", "-q", "-m", "init"}} {
		git(t, repo, args...)
	}

	return repo
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()

	cmd := exec.CommandContext(context.Background(), "git", args...) //nolint:gosec // Tests supply the arguments.
	cmd.Dir = dir

	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t",
		"GIT_COMMITTER_EMAIL=t@t", "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=commit.gpgsign", "GIT_CONFIG_VALUE_0=false")

	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// madeWorktrees creates a worktree for each id in repo and returns their paths by ID.
func madeWorktrees(t *testing.T, repo string, ids ...string) map[string]string {
	t.Helper()

	paths := map[string]string{}

	for _, id := range ids {
		wt, err := worktree.Create(context.Background(), repo, id)
		if err != nil {
			t.Fatal(err)
		}

		paths[id] = wt.Path
	}

	return paths
}

func TestCleanCommandRemovesOnlyTheTarget(t *testing.T) {
	tests := []struct {
		name     string
		args     string
		wantKept []string
	}{
		{"all by default", "", nil},
		{"all by name", "all", nil},
		{"one", "one", []string{"two"}},
		{"unmatched", "other", []string{"one", "two"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newRepo(t)
			paths := madeWorktrees(t, repo, "one", "two")

			resp := hosttest.ServeWith(t, Extension(), hosttest.Options{Cwd: repo}).Command(CleanCommand, tt.args)
			if resp.Error != nil {
				t.Fatalf("command failed: %s", resp.Error.Message)
			}

			for id, path := range paths {
				_, err := os.Stat(path)
				kept := err == nil

				if want := slices.Contains(tt.wantKept, id); kept != want {
					t.Errorf("worktree %s kept = %v, want %v", id, kept, want)
				}
			}
		})
	}
}
