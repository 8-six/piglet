package jobs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLogCap(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "log")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()

	w := &limitedWriter{file: f, remaining: logCap}

	chunk := make([]byte, 1<<20)
	for i := range chunk {
		chunk[i] = 'a'
	}

	for range 64 {
		_, err = w.Write(chunk)
		if err != nil {
			t.Fatal(err)
		}
	}

	_, err = w.Write([]byte("last output"))
	if err != nil {
		t.Fatal(err)
	}

	_, err = w.Write([]byte(" newest"))
	if err != nil {
		t.Fatal(err)
	}

	info, err := f.Stat()
	if err != nil || info.Size() > logCap {
		t.Fatalf("size: %v %v", info, err)
	}

	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(data), truncationMarker) || !strings.HasSuffix(string(data), "last output newest") {
		t.Fatal("missing marker or latest output")
	}
}

func TestLogDirectoryRejectsSymlinks(t *testing.T) {
	base := t.TempDir()

	err := os.Symlink(t.TempDir(), filepath.Join(base, "link"))
	if err != nil {
		t.Fatal(err)
	}

	_, err = createLog(filepath.Join(base, "link"), "a.log")
	if err == nil {
		t.Fatal("accepted symlink")
	}
}

func TestLogDirectoryRejectsInsecurePermissions(t *testing.T) {
	dir := t.TempDir()

	err := os.Chmod(dir, 0o755) //nolint:gosec // This test deliberately creates an insecure directory.
	if err != nil {
		t.Fatal(err)
	}

	_, err = createLog(dir, "a.log")
	if err == nil {
		t.Fatal("accepted a directory accessible to other users")
	}
}

func TestTailRejectsSymlinksAndDirectories(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "link")

	err := os.Symlink(filepath.Join(dir, "target"), path)
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{path, dir} {
		_, err = Tail(name, 100)
		if err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}
