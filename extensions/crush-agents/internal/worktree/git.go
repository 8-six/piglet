package worktree

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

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
