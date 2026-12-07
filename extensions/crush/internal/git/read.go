package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	// Debounce is the least time between two runs of git.
	Debounce = 500 * time.Millisecond

	timeout = 2 * time.Second // a git run that takes longer is dropped
)

// Read asks git about dir; nil when dir is not in a repository or git is missing or too slow.
func Read(ctx context.Context, dir string) *Status {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	//nolint:gosec // dir is the session cwd
	status := exec.CommandContext(ctx, "git", "-C", dir, "--no-optional-locks", "status",
		"--porcelain=v2", "--branch", "--show-stash")

	out, err := status.Output()
	if err != nil {
		return nil
	}

	g := Parse(string(out))

	//nolint:gosec // as above
	gitDir, err := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--absolute-git-dir").Output()
	if err == nil {
		g.State = Operation(strings.TrimSpace(string(gitDir)))
	}

	return &g
}

// Operation names the operation in progress in gitDir, from the files git leaves there.
func Operation(gitDir string) string {
	markers := []struct{ name, state string }{
		{"rebase-merge", "rebase"},
		{"rebase-apply", "rebase"},
		{"MERGE_HEAD", "merge"},
		{"CHERRY_PICK_HEAD", "cherry-pick"},
		{"REVERT_HEAD", "revert"},
		{"BISECT_LOG", "bisect"},
	}

	for _, m := range markers {
		_, err := os.Stat(filepath.Join(gitDir, m.name))
		if err == nil {
			return m.state
		}
	}

	return ""
}
