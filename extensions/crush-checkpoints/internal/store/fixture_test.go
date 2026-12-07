package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func read(t *testing.T, p string) string {
	t.Helper()

	b, err := os.ReadFile(p) //nolint:gosec // a test file
	if errors.Is(err, os.ErrNotExist) {
		return "<absent>"
	}

	if err != nil {
		t.Fatal(err)
	}

	return string(b)
}

func write(t *testing.T, p, content string) {
	t.Helper()

	err := os.MkdirAll(filepath.Dir(p), 0o755) //nolint:gosec // test directory
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(p, []byte(content), 0o644) //nolint:gosec // test file
	if err != nil {
		t.Fatal(err)
	}
}

// edit is what a tool does, framed by the extension's events.
func edit(t *testing.T, s *Store, p, content string) {
	t.Helper()

	turn, err := s.Before(p)
	if err != nil {
		t.Fatal(err)
	}

	write(t, p, content)

	err = s.After(turn, p)
	if err != nil {
		t.Fatal(err)
	}
}

// openStore is a store for workspace ws, with its data outside it.
func openStore(t *testing.T, ws string) *Store {
	t.Helper()

	s, err := Open(t.TempDir(), ws)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = s.Close() })

	return s
}

// breakIndex makes every later index save fail: a directory with content sits where index.json goes.
func breakIndex(t *testing.T, s *Store) {
	t.Helper()

	p := filepath.Join(s.dir, indexFile)

	err := os.Remove(p)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}

	write(t, filepath.Join(p, "keep"), "x")
}

// readOnly makes dir refuse changes for the test; the test is skipped as root, which ignores the mode.
func readOnly(t *testing.T, dir string) {
	t.Helper()

	if os.Geteuid() == 0 {
		t.Skip("root ignores directory modes")
	}

	err := os.Chmod(dir, 0o500) //nolint:gosec // a test directory
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) }) //nolint:gosec // lets the temp dir be removed
}
