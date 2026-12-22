// Package worktree gives a subagent its own git worktree holding a copy of the current working tree: tracked files as
// they are now, uncommitted changes and untracked files included, ignored files left out.
package worktree

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"golang.org/x/sys/unix"
)

// cloner clones files copy-on-write and remembers when the filesystem refuses, so later files are copied without trying
// again.
type cloner struct {
	// unsupported is set once the filesystem refused a clone.
	unsupported atomic.Bool
}

// newCloner is a cloner that has not been refused yet.
func newCloner() *cloner { return &cloner{} }

// clone copies src to dst copy-on-write when it can, else byte by byte, and returns the method used.
func (c *cloner) clone(src, dst string, perm os.FileMode) (string, error) {
	if !c.unsupported.Load() {
		method, ok, err := cloneFile(src, dst, perm)
		if err != nil {
			return "", err
		}

		if ok {
			return method, nil
		}

		c.unsupported.Store(true)
	}

	return "copy", copyFile(src, dst, perm)
}

// copyFile is the fallback: a plain byte copy.
func copyFile(src, dst string, perm os.FileMode) error {
	in, err := os.Open(src) //nolint:gosec // The source is a path selected from the working tree.
	if err != nil {
		return err
	}

	defer func() { _ = in.Close() }()

	//nolint:gosec // Destination is the worktree copy.
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}

	_, err = io.Copy(out, in)
	if err != nil {
		_ = out.Close() // nothing to do if close fails after the data is written

		return err
	}

	return out.Close()
}

// cloneFile shares src's blocks with dst through FICLONE (btrfs, XFS, bcachefs, overlay on those).
func cloneFile(src, dst string, perm os.FileMode) (method string, ok bool, err error) {
	in, err := os.Open(src) //nolint:gosec // The source is a path selected from the working tree.
	if err != nil {
		return "", false, err
	}

	defer func() { _ = in.Close() }()

	//nolint:gosec // Destination is the worktree copy.
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return "", false, err
	}

	cloneErr := unix.IoctlFileClone(int(out.Fd()), int(in.Fd()))
	closeErr := out.Close()

	if cloneErr != nil {
		_ = os.Remove(dst) // best-effort cleanup; the file may already be gone

		if unsupported(cloneErr) {
			return "", false, nil
		}

		return "", false, cloneErr
	}

	return "reflink", true, closeErr
}

// unsupported reports whether err means the filesystem cannot clone files.
func unsupported(err error) bool {
	return errors.Is(err, unix.EOPNOTSUPP) || errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EXDEV) ||
		errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOTTY) || errors.Is(err, unix.ENOSYS) ||
		errors.Is(err, unix.EPERM)
}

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

// git runs git in dir and returns trimmed stdout.
func git(ctx context.Context, dir string, args ...string) (string, error) {
	out, err := gitRaw(ctx, dir, args...)

	return strings.TrimSpace(string(out)), err
}

// gitRaw runs git in dir and returns its stdout; stderr goes in the error.
func gitRaw(ctx context.Context, dir string, args ...string) ([]byte, error) {
	//nolint:gosec // Arguments are passed directly to git, without a shell.
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)

	var stdout, stderr bytes.Buffer

	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	err := cmd.Run()
	if err != nil {
		return nil, gitError{args: strings.Join(args, " "), message: firstLine(stderr.String(), err.Error())}
	}

	return stdout.Bytes(), nil
}

// gitError is a failed git command: the arguments it ran with and the first line git printed on stderr.
type gitError struct{ args, message string }

// Error names the failed git command and why it failed.
func (e gitError) Error() string { return fmt.Sprintf("git %s: %s", e.args, e.message) }

// firstLine is the first line of s trimmed, or fallback when s is blank.
func firstLine(s, fallback string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return fallback
	}

	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}

	return s
}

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

// Remove deletes the worktree.
func Remove(ctx context.Context, wt *Worktree, deleteBranch bool) error { //nolint:revive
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
}

// BranchPrefix names the branches of subagent worktrees.
const BranchPrefix = "pig-agents/"
