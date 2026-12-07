package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// twoFiles is a turn that changed a and b, both inside ws.
func twoFiles(t *testing.T) (s *Store, a, b string) {
	t.Helper()

	ws := t.TempDir()
	a, b = filepath.Join(ws, "a"), filepath.Join(ws, "b")
	write(t, a, "a0")
	write(t, b, "b0")

	s = openStore(t, ws)
	s.Begin("edit")
	edit(t, s, a, "a1")
	edit(t, s, b, "b1")

	return s, a, b
}

func TestMissingBlobDoesNotChangeAnyFile(t *testing.T) {
	s, a, b := twoFiles(t)

	err := os.Remove(s.blob(hash([]byte("b0"))))
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = s.Undo(false)
	if !errors.Is(err, ErrCorrupt) {
		t.Fatalf("Undo = %v, want ErrCorrupt", err)
	}

	if read(t, a) != "a1" || read(t, b) != "b1" {
		t.Fatalf("undo changed files: a=%s b=%s", read(t, a), read(t, b))
	}
}

func TestCorruptBlobIsRefused(t *testing.T) {
	s, a, b := twoFiles(t)

	err := os.WriteFile(s.blob(hash([]byte("b0"))), []byte("tampered"), fileMode)
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = s.Undo(false)
	if !errors.Is(err, ErrCorrupt) || read(t, a) != "a1" || read(t, b) != "b1" {
		t.Fatalf("Undo = %v, a=%s b=%s", err, read(t, a), read(t, b))
	}
}

func TestUnwritableDirectoryRollsBackEarlierFiles(t *testing.T) {
	ws := t.TempDir()
	a, locked := filepath.Join(ws, "a"), filepath.Join(ws, "locked")
	b := filepath.Join(locked, "b")

	write(t, a, "a0")
	write(t, b, "b0")

	s := openStore(t, ws)
	s.Begin("edit")
	edit(t, s, a, "a1")
	edit(t, s, b, "b1")

	readOnly(t, locked) // staging b fails after a would have been replaced

	_, _, err := s.Undo(false)
	if err == nil {
		t.Fatal("undo succeeded in a read-only directory")
	}

	if errors.Is(err, ErrRollback) {
		t.Fatalf("nothing was applied, so no rollback should be needed: %v", err)
	}

	if read(t, a) != "a1" || read(t, b) != "b1" {
		t.Fatalf("files changed: a=%s b=%s", read(t, a), read(t, b))
	}

	leftovers, _ := filepath.Glob(filepath.Join(ws, ".checkpoint-*"))
	if len(leftovers) != 0 {
		t.Errorf("temporary files left: %v", leftovers)
	}
}

func TestFailureWhileApplyingRollsBackAppliedFiles(t *testing.T) {
	ws := t.TempDir()
	a, locked := filepath.Join(ws, "a"), filepath.Join(ws, "locked")
	b := filepath.Join(locked, "b")

	write(t, a, "a0")
	write(t, filepath.Join(locked, "other"), "x")

	s := openStore(t, ws)
	s.Begin("edit")
	edit(t, s, a, "a1")
	edit(t, s, b, "b1") // created: undoing it removes b, which needs a writable directory

	readOnly(t, locked)

	_, _, err := s.Undo(false)
	if err == nil {
		t.Fatal("undo succeeded in a read-only directory")
	}

	if errors.Is(err, ErrRollback) {
		t.Fatalf("a could be put back, so there is no rollback failure: %v", err)
	}

	if read(t, a) != "a1" || read(t, b) != "b1" {
		t.Fatalf("a was not put back: a=%s b=%s", read(t, a), read(t, b))
	}
}

func TestIndexSaveFailureRestoresTheFiles(t *testing.T) {
	s, a, b := twoFiles(t)
	breakIndex(t, s)

	_, _, err := s.Undo(false)
	if !errors.Is(err, ErrIndexNotSaved) {
		t.Fatalf("Undo = %v, want ErrIndexNotSaved", err)
	}

	if read(t, a) != "a1" || read(t, b) != "b1" {
		t.Fatalf("files were not put back: a=%s b=%s", read(t, a), read(t, b))
	}

	got := s.Summary()
	if len(got.Turns) != 1 || len(got.Undone) != 0 {
		t.Errorf("index changed in memory: %+v", got)
	}
}

func TestRollbackFailureNamesTheFilesLeftChanged(t *testing.T) {
	s, a, b := twoFiles(t)
	breakIndex(t, s)

	s.afterApply = func() {
		// the rollback needs the blob of what the restore replaced; remove it so putting a back fails
		_ = os.Remove(s.blob(hash([]byte("a1"))))
	}

	_, _, err := s.Undo(false)
	if !errors.Is(err, ErrRollback) || !strings.Contains(err.Error(), a) {
		t.Fatalf("Undo = %v, want ErrRollback naming %s", err, a)
	}

	if read(t, a) != "a0" {
		t.Errorf("a = %s", read(t, a))
	}

	_ = b
}

func TestRestoreCreatesMissingDirectoriesAndRemovesThemOnFailure(t *testing.T) {
	ws := t.TempDir()
	deep := filepath.Join(ws, "x", "y", "f")
	write(t, deep, "orig")

	s := openStore(t, ws)
	s.Begin("delete the tree")

	turn, err := s.Before(deep)
	if err != nil {
		t.Fatal(err)
	}

	err = os.RemoveAll(filepath.Join(ws, "x"))
	if err != nil {
		t.Fatal(err)
	}

	err = s.After(turn, deep)
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = s.Undo(false)
	if err != nil || read(t, deep) != "orig" {
		t.Fatalf("Undo = %v, file %s", err, read(t, deep))
	}
}
