package atomicfile

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWrite_ReplacesThroughASymlinkAndLeavesNoTemporary(t *testing.T) {
	dir := t.TempDir()
	target, link := filepath.Join(dir, "target"), filepath.Join(dir, "link")

	err := errors.Join(Write(target, []byte("one"), 0o600), os.Symlink(target, link), Write(link, []byte("two"), 0o600))
	if err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(target) //nolint:gosec // the test's own file
	entries, listErr := os.ReadDir(dir)

	if err != nil || listErr != nil || string(data) != "two" || len(entries) != 2 {
		t.Fatalf("target = %q, %v; entries = %v", data, err, entries)
	}
}

func TestCheckJSON_RefusesOnlyABrokenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.json")

	for text, broken := range map[string]bool{"": false, `{"a":1}`: false, `{"a":1,}`: true, `[1]`: true} {
		err := os.WriteFile(path, []byte(text), 0o600)
		if err != nil {
			t.Fatal(err)
		}

		if got := errors.Is(CheckJSON(path), ErrBroken); got != broken {
			t.Errorf("CheckJSON(%q) broken = %v", text, got)
		}
	}

	err := CheckJSON(path + ".missing")
	if err != nil {
		t.Error(err)
	}
}
