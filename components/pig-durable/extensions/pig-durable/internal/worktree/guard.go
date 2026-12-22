package worktree

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// lockPrefix starts the reason of our worktree locks, followed by the process ID.
const lockPrefix = "pig-agents pid "

// snapshotName is the file, in the worktree's git directory, with the tree it was created with.
const snapshotName = "pig-agents-snapshot"

// protect records what the new worktree holds, which includes the parent's uncommitted changes, and locks it for this
// process.
func protect(ctx context.Context, wt *Worktree) error {
	tree, gitDir, err := treeOf(ctx, wt.Path)
	if err != nil {
		return err
	}

	err = os.WriteFile(filepath.Join(gitDir, snapshotName), []byte(tree), filePerm)
	if err != nil {
		return err
	}

	_, err = git(ctx, wt.Repo, "worktree", "lock", "--reason", lockPrefix+strconv.Itoa(os.Getpid()), wt.Path)

	return err
}

// InUse reports whether another live process holds the worktree.
func InUse(wt *Worktree) bool {
	pid, err := strconv.Atoi(strings.TrimPrefix(wt.Lock, lockPrefix))
	if err != nil || pid == os.Getpid() {
		return false
	}

	err = syscall.Kill(pid, 0)

	return err == nil || errors.Is(err, syscall.EPERM)
}

// Dirty reports whether removing the worktree would lose work: changes neither committed nor in the tree it was created
// with.
func Dirty(ctx context.Context, wt *Worktree) (bool, error) {
	_, err := os.Stat(wt.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	status, err := git(ctx, wt.Path, "status", "--porcelain")
	if err != nil || status == "" {
		return false, err
	}

	tree, gitDir, err := treeOf(ctx, wt.Path)
	if err != nil {
		return false, err
	}

	created, err := os.ReadFile(filepath.Join(gitDir, snapshotName)) //nolint:gosec // our own file
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}

	return string(created) != tree, err
}

// treeOf writes the worktree's files, ignored ones aside, as a git tree, through a scratch index.
func treeOf(ctx context.Context, path string) (tree, gitDir string, err error) {
	gitDir, err = git(ctx, path, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return "", "", err
	}

	index := filepath.Join(gitDir, "pig-agents-index")
	defer func() { _ = os.Remove(index) }() // a leftover is overwritten next time

	data, err := os.ReadFile(filepath.Join(gitDir, "index")) //nolint:gosec // git's own index
	if err == nil {
		err = os.WriteFile(index, data, filePerm) //nolint:gosec // in the worktree's git directory
	}

	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", "", fmt.Errorf("copy the index: %w", err)
	}

	env := "GIT_INDEX_FILE=" + index

	_, err = gitEnv(ctx, path, env, "add", "-A")
	if err != nil {
		return "", "", err
	}

	out, err := gitEnv(ctx, path, env, "write-tree")

	return strings.TrimSpace(string(out)), gitDir, err
}

const filePerm = 0o600
