package worktree

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCopyFile(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "source"), filepath.Join(dir, "copy")

	err := os.WriteFile(src, []byte("working tree"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	err = copyFile(src, dst, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(dst) //nolint:gosec // The path is inside this test's temporary directory.
	if err != nil || string(got) != "working tree" {
		t.Fatalf("copy = %q, %v", got, err)
	}
}
