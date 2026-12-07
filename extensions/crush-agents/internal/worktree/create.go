package worktree

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// Root returns the directory that holds the worktrees of the repository containing cwd.
func Root(ctx context.Context, cwd string) (string, error) {
	common, err := git(ctx, cwd, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", err
	}

	return filepath.Join(common, "crush-agents", "worktrees"), nil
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

	wt.Dir = wt.Path

	rel, err := filepath.Rel(top, cwd)
	if err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
		wt.Dir = filepath.Join(wt.Path, rel)
	}

	return wt, nil
}

// populate copies tracked and untracked, non-ignored files from top into the worktree.
func populate(ctx context.Context, top string, wt *Worktree) error {
	out, err := gitRaw(ctx, top, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return err
	}

	seen := map[string]bool{}

	var files []string

	for name := range bytes.SplitSeq(out, []byte{0}) {
		if len(name) > 0 && !seen[string(name)] {
			seen[string(name)] = true
			files = append(files, string(name))
		}
	}

	jobs := make(chan string)

	var (
		mu       sync.Mutex
		methods  = map[string]int{}
		firstErr error
		wg       sync.WaitGroup
	)

	cloner := newCloner()

	startCopyWorkers(&wg, jobs, cloner, top, wt, &mu, methods, &firstErr)

	for _, name := range files {
		if ctx.Err() != nil {
			break
		}

		jobs <- name
	}

	close(jobs)
	wg.Wait()

	if firstErr != nil {
		return firstErr
	}

	err = ctx.Err()
	if err != nil {
		return err
	}

	wt.Method = describe(methods)

	return nil
}

const (
	copyWorkers   = 8
	directoryPerm = 0o755
)

func startCopyWorkers(wg *sync.WaitGroup, jobs <-chan string, cloner *cloner, top string, wt *Worktree,
	mu *sync.Mutex, methods map[string]int, firstErr *error,
) {
	for range copyWorkers {
		wg.Go(func() {
			for name := range jobs {
				method, err := copyEntry(cloner, filepath.Join(top, name), filepath.Join(wt.Path, name))

				mu.Lock()

				if err != nil && *firstErr == nil {
					*firstErr = fmt.Errorf("copy %s: %w", name, err)
				}

				if method != "" {
					methods[method]++
					wt.Files++
				}

				mu.Unlock()
			}
		})
	}
}

// copyEntry copies one path; it returns "" for an entry that is skipped (deleted file, submodule).
func copyEntry(c *cloner, src, dst string) (string, error) {
	info, err := os.Lstat(src)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil // deleted in the working tree: stays deleted in the copy
	}

	if err != nil {
		return "", err
	}

	err = os.MkdirAll(filepath.Dir(dst), directoryPerm)
	if err != nil {
		return "", err
	}

	switch {
	case info.Mode()&os.ModeSymlink != 0:
		target, err := os.Readlink(src)
		if err != nil {
			return "", err
		}

		return "symlink", os.Symlink(target, dst)
	case info.IsDir():
		return "", nil // a submodule: not copied
	case info.Mode().IsRegular():
		return c.clone(src, dst, info.Mode().Perm())
	}

	return "", nil
}

// describe joins the copy methods used, sorted, with +; symlinks are left out and "none" means no files.
func describe(methods map[string]int) string {
	var names []string

	for name := range methods {
		if name != "symlink" {
			names = append(names, name)
		}
	}

	slices.Sort(names)

	if len(names) == 0 {
		return "none"
	}

	return strings.Join(names, "+")
}
