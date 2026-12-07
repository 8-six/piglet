package worktree

import (
	"io"
	"testing"

	"golang.org/x/sys/unix"
)

func TestUnsupportedCloneErrors(t *testing.T) {
	if !unsupported(unix.EXDEV) || !unsupported(unix.EOPNOTSUPP) {
		t.Fatal("filesystem clone limitations should trigger fallback")
	}

	if unsupported(io.EOF) {
		t.Fatal("unrelated error should not trigger fallback")
	}
}
