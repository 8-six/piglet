// Package worktree gives a subagent a git worktree with the current tree, uncommitted and untracked files included.
package worktree

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Root returns the directory that holds the worktrees of the repository containing cwd.
func Root(ctx context.Context, cwd string) (string, error) {
	common, err := git(ctx, cwd, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", err
	}

	return filepath.Join(common, "pig-agents", "worktrees"), nil
}

var errNoCommit = errors.New("the repository has no commit yet; a worktree needs one")

// Create makes worktree id for the repository that contains cwd.
func Create(ctx context.Context, cwd, id string) (*Worktree, error) {
	top, err := git(ctx, cwd, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, fmt.Errorf("not a git repository: %w", err)
	}

	base, err := git(ctx, top, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return nil, errNoCommit
	}

	root, err := Root(ctx, top)
	if err != nil {
		return nil, err
	}

	wt := &Worktree{ID: id, Path: filepath.Join(root, id), Branch: BranchPrefix + id, Base: base, Repo: top}

	err = os.MkdirAll(root, directoryPerm)
	if err != nil {
		return nil, err
	}

	_, err = git(ctx, top, "worktree", "add", "--no-checkout", "-b", wt.Branch, wt.Path, base)
	if err != nil {
		return nil, err
	}

	err = populate(ctx, top, wt)
	if err != nil {
		cleanupErr := Remove(context.WithoutCancel(ctx), wt, true)

		return nil, errors.Join(err, cleanupErr)
	}

	// The index of a --no-checkout worktree is empty: reset it to HEAD so status shows the copied changes.
	_, err = git(ctx, wt.Path, "reset", "-q")
	if err != nil {
		cleanupErr := Remove(context.WithoutCancel(ctx), wt, true)

		return nil, errors.Join(err, cleanupErr)
	}

	err = protect(ctx, wt)
	if err != nil {
		cleanupErr := Remove(context.WithoutCancel(ctx), wt, true)

		return nil, errors.Join(err, cleanupErr)
	}

	wt.Dir = wt.Path

	rel, err := filepath.Rel(top, cwd)
	if err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
		wt.Dir = filepath.Join(wt.Path, rel)
	}

	return wt, nil
}

// Remove deletes the worktree.
func Remove(ctx context.Context, wt *Worktree, deleteBranch bool) error { //nolint:revive
	_, err := os.Stat(wt.Path)
	if err == nil {
		// An error means it was not locked.
		_, _ = git(ctx, wt.Repo, "worktree", "unlock", wt.Path)

		_, err = git(ctx, wt.Repo, "worktree", "remove", "--force", wt.Path)
		if err != nil {
			return err
		}
	}

	_, err = git(ctx, wt.Repo, "worktree", "prune")
	if err != nil {
		return err
	}

	if !deleteBranch {
		return nil
	}

	count, err := git(ctx, wt.Repo, "rev-list", "--count", wt.Base+".."+wt.Branch)
	if err == nil && count == "0" {
		_, err := git(ctx, wt.Repo, "branch", "-D", wt.Branch)

		return err
	}

	return err
}

// List returns the worktrees pig-agents made for the repository containing cwd.
func List(ctx context.Context, cwd string) ([]*Worktree, error) {
	top, err := git(ctx, cwd, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}

	root, err := Root(ctx, top)
	if err != nil {
		return nil, err
	}

	out, err := git(ctx, top, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}

	list := parseList(out, root, top)

	for _, wt := range list {
		wt.Base, _ = git(ctx, top, "merge-base", "HEAD", wt.Branch)
	}

	return list, nil
}

// parseList reads `git worktree list --porcelain`, keeping the worktrees under root.
func parseList(out, root, top string) []*Worktree {
	var (
		list []*Worktree
		cur  *Worktree
	)

	for line := range strings.SplitSeq(out, "\n") {
		key, value, _ := strings.Cut(line, " ")

		switch {
		case key == "worktree":
			cur = nil

			if after, ok := strings.CutPrefix(value, root+string(os.PathSeparator)); ok {
				cur = &Worktree{ID: after, Path: value, Dir: value, Repo: top}
				list = append(list, cur)
			}
		case cur == nil:
		case key == "locked":
			cur.Lock = value
		case key == "branch":
			cur.Branch = strings.TrimPrefix(value, "refs/heads/")
		default:
		}
	}

	return list
}

// Worktree describes one created worktree.
type Worktree struct {
	ID string `json:"id"`
	// Path is the worktree root; Dir is the directory matching the caller's working directory inside it.
	Path string `json:"path"`
	// Dir is the caller's working directory inside the worktree.
	Dir string `json:"dir"`
	// Branch is the new branch, `pig-agents/<id>`; Base the commit it starts from.
	Branch string `json:"branch"`
	// Base is the commit the branch starts from.
	Base string `json:"base"`
	// Repo is the main checkout's root.
	Repo string `json:"repo"`
	// Method is how files were populated: "reflink", "copy" or a mix such as "reflink+copy".
	Method string `json:"method"`
	// Files counts the files populated.
	Files int `json:"files"`
	// Lock is the reason of the git worktree lock, set by [List].
	Lock string `json:"-"`
}

// BranchPrefix names the branches of subagent worktrees.
const BranchPrefix = "pig-agents/"
