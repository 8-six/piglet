package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteDurableReplacesContent(t *testing.T) {
	dir := t.TempDir()

	err := writeDurable(dir, "index", []byte("first"))
	if err != nil {
		t.Fatal(err)
	}

	err = writeDurable(dir, "index", []byte("second"))
	if err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filepath.Join(dir, "index")) //nolint:gosec // test file
	if err != nil || string(data) != "second" {
		t.Fatalf("content = %q, %v", data, err)
	}
}
