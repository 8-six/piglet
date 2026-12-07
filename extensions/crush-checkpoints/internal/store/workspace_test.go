package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRejectsPathsOutsideTheWorkspace(t *testing.T) {
	ws, outside := t.TempDir(), t.TempDir()

	err := os.Symlink(outside, filepath.Join(ws, "link"))
	if err != nil {
		t.Fatal(err)
	}

	s := openStore(t, ws)
	s.Begin("p")

	tests := []struct {
		name string
		path string
	}{
		{"absolute elsewhere", filepath.Join(outside, "f")},
		{"symlinked directory", filepath.Join(ws, "link", "f")},
		{"parent element", ws + "/../escape"},
		{"relative", "f"},
		{"the root itself", ws},
	}

	for _, tt := range tests {
		_, err := s.Before(tt.path)
		if !errors.Is(err, ErrOutsideWorkspace) {
			t.Errorf("%s: Before = %v", tt.name, err)
		}
	}
}

func TestSymlinkSwappedIntoPlaceNeverWritesOutside(t *testing.T) {
	ws, outside := t.TempDir(), t.TempDir()
	dir := filepath.Join(ws, "dir")
	p := filepath.Join(dir, "f")
	write(t, p, "orig")

	s := openStore(t, ws)
	s.Begin("edit")
	edit(t, s, p, "agent")

	// After the agent finished, the directory is replaced by a symlink pointing outside the workspace.
	err := os.RemoveAll(dir)
	if err != nil {
		t.Fatal(err)
	}

	err = os.Symlink(outside, dir)
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = s.Undo(true)
	if err == nil {
		t.Fatal("undo followed a symlink out of the workspace")
	}

	entries, readErr := os.ReadDir(outside)
	if readErr != nil || len(entries) != 0 {
		t.Fatalf("the outside directory was written: %v %v", entries, readErr)
	}
}

func TestPathUnderTheWorkspaceAsGivenIsAccepted(t *testing.T) {
	target := t.TempDir()
	link := filepath.Join(t.TempDir(), "ws")

	err := os.Symlink(target, link)
	if err != nil {
		t.Fatal(err)
	}

	s := openStore(t, link)
	s.Begin("p")

	p := filepath.Join(link, "f")
	write(t, p, "x")

	_, err = s.Before(p)
	if err != nil {
		t.Fatalf("Before(%s) = %v", p, err)
	}

	_, err = s.Before(filepath.Join(target, "f"))
	if err != nil {
		t.Fatalf("Before under the resolved root = %v", err)
	}
}

func TestSymlinkFileIsNotKept(t *testing.T) {
	ws, outside := t.TempDir(), t.TempDir()
	secret := filepath.Join(outside, "secret")
	write(t, secret, "s")

	p := filepath.Join(ws, "l")

	err := os.Symlink(secret, p)
	if err != nil {
		t.Fatal(err)
	}

	s := openStore(t, ws)
	s.Begin("p")

	_, err = s.Before(p)
	if !errors.Is(err, ErrUnsupportedFile) {
		t.Fatalf("Before(symlink) = %v", err)
	}
}
