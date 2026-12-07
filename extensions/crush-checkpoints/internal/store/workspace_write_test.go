package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWorkspaceStagesAndInstallsFile(t *testing.T) {
	root := t.TempDir()

	w, err := openWorkspace(root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.rt.Close() }()

	_, err = w.ensureDir("nested")
	if err != nil {
		t.Fatal(err)
	}

	staged, err := w.stage("nested/file", []byte("content"), 0o644)
	if err != nil {
		t.Fatal(err)
	}

	err = w.install(staged, "nested/file")
	if err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filepath.Join(root, "nested/file")) //nolint:gosec // test file
	if err != nil || string(data) != "content" {
		t.Fatalf("content = %q, %v", data, err)
	}
}
