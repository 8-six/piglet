package worktree

import (
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestCloner_FallsBackToCopy(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	writeFile(t, src, "data")

	c := newCloner()

	method, err := c.clone(src, dst, 0o600)
	if err != nil || (method != "copy" && method != "reflink") {
		t.Fatalf("clone = %q, %v", method, err)
	}

	assertFile(t, dst, "data")

	_, err = c.clone(src+"none", dst, 0o600)
	if err == nil {
		t.Error("a missing source was cloned")
	}

	if !unsupported(unix.EXDEV) || unsupported(unix.ENOSPC) {
		t.Error("unsupported errors are misjudged")
	}
}
