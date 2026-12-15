package worktree

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Changes summarizes what a subagent left in its worktree.
type Changes struct {
	// Commits counts commits on the branch since Base.
	Commits     int
	Uncommitted int
}

// Inspect counts commits on the branch since Base and uncommitted entries.
func Inspect(ctx context.Context, wt *Worktree) (Changes, error) {
	var c Changes

	count, err := git(ctx, wt.Path, "rev-list", "--count", wt.Base+"..HEAD")
	if err != nil {
		return c, err
	}

	c.Commits, _ = strconv.Atoi(count) // a malformed count stays 0

	status, err := git(ctx, wt.Path, "status", "--porcelain")
	if err != nil {
		return c, err
	}

	if status != "" {
		c.Uncommitted = len(strings.Split(status, "\n"))
	}

	return c, nil
}

// Summary is the one line given to the model and the user.
func (c Changes) Summary(wt *Worktree) string {
	return fmt.Sprintf("worktree %s on branch %s (from %s): %d commit(s), %d uncommitted change(s); nothing was merged",
		wt.Path, wt.Branch, short(wt.Base), c.Commits, c.Uncommitted)
}

// short is a commit hash cut to 10 characters.
func short(sha string) string {
	const shortHashLength = 10
	if len(sha) > shortHashLength {
		return sha[:shortHashLength]
	}

	return sha
}

// Remove deletes the worktree. With deleteBranch the branch goes too, but only when it holds no commits beyond Base, so
// finished work is never lost.
//
//nolint:revive // The flag is part of the existing removal API.
func Remove(ctx context.Context, wt *Worktree, deleteBranch bool) error {
	_, err := os.Stat(wt.Path)
	if err == nil {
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

// List returns the worktrees crush-agents made for the repository containing cwd.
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

	var (
		list []*Worktree
		cur  *Worktree
	)

	for line := range strings.SplitSeq(out, "\n") {
		switch {
		case strings.HasPrefix(line, "worktree "):
			cur = nil

			path := strings.TrimPrefix(line, "worktree ")
			if after, ok := strings.CutPrefix(path, root+string(os.PathSeparator)); ok {
				cur = &Worktree{ID: after, Path: path, Dir: path, Repo: top}
				list = append(list, cur)
			}

		case cur != nil && strings.HasPrefix(line, "branch refs/heads/"):
			cur.Branch = strings.TrimPrefix(line, "branch refs/heads/")
		default:
		}
	}

	for _, wt := range list {
		wt.Base, _ = git(ctx, top, "merge-base", "HEAD", wt.Branch)
	}

	return list, nil
}
