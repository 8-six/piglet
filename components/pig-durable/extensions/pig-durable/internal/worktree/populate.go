package worktree

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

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
	directoryPerm = 0o750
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
