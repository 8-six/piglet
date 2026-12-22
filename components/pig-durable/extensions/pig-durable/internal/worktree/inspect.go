package worktree

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"slices"
	"strconv"
	"strings"
)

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
	return gitEnv(ctx, dir, "", args...)
}

// gitEnv is gitRaw with one extra environment variable, "" for none.
func gitEnv(ctx context.Context, dir, env string, args ...string) ([]byte, error) {
	//nolint:gosec // Arguments are passed directly to git, without a shell.
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)

	var stdout, stderr bytes.Buffer

	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	if env != "" {
		cmd.Env = append(cmd.Environ(), env)
	}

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
