package worktree

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCopyEntry_HandlesEachKind(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "f"), "x")

	err := os.Symlink("f", filepath.Join(dir, "l"))
	if err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(dir, "out")

	for name, want := range map[string]string{"l": "symlink", "gone": "", ".": ""} {
		method, copyErr := copyEntry(newCloner(), filepath.Join(dir, name), filepath.Join(out, "n-"+name))
		if copyErr != nil || method != want {
			t.Errorf("copy %s = %q, %v", name, method, copyErr)
		}
	}
}
