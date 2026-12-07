package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestUndoRedo(t *testing.T) {
	ws := t.TempDir()
	a, b := filepath.Join(ws, "a.txt"), filepath.Join(ws, "b.txt")
	write(t, a, "a0")

	s := openStore(t, ws)

	s.Begin("first")
	edit(t, s, a, "a1")
	edit(t, s, a, "a2") // a second edit in the same turn keeps the first original

	s.Begin("empty turn is dropped")
	s.Begin("second")
	edit(t, s, b, "b1") // created

	if got := s.Summary().Turns; len(got) != 2 {
		t.Fatalf("turns = %+v", got)
	}

	_, _, err := s.Undo(false)
	if err != nil {
		t.Fatal(err)
	}

	if read(t, b) != "<absent>" || read(t, a) != "a2" {
		t.Errorf("after undo 1: a=%s b=%s", read(t, a), read(t, b))
	}

	_, _, err = s.Undo(false)
	if err != nil {
		t.Fatal(err)
	}

	if read(t, a) != "a0" {
		t.Errorf("after undo 2: a=%s", read(t, a))
	}

	_, _, err = s.Undo(false)
	if !errors.Is(err, ErrNothingToUndo) {
		t.Errorf("third undo = %v, want nothing to undo", err)
	}

	_, _, err = s.Redo(false)
	if err != nil {
		t.Fatal(err)
	}

	if read(t, a) != "a2" {
		t.Errorf("after redo: a=%s", read(t, a))
	}

	// A new change clears what is left to redo.
	s.Begin("third")
	edit(t, s, a, "a3")

	if got := s.Summary().Undone; len(got) != 0 {
		t.Errorf("undone = %d after a new change", len(got))
	}
}

func TestUndoToRestoresEveryNewerTurn(t *testing.T) {
	ws := t.TempDir()
	a := filepath.Join(ws, "a.txt")
	write(t, a, "a0")

	s := openStore(t, ws)

	for _, step := range []string{"a1", "a2", "a3"} {
		s.Begin(step)
		edit(t, s, a, step)
	}

	id := s.Summary().Turns[1].ID

	done, _, err := s.UndoTo(id, false)
	if err != nil || len(done) != 2 {
		t.Fatalf("UndoTo = %d turns, %v", len(done), err)
	}

	if read(t, a) != "a1" {
		t.Errorf("a = %s, want the state before the chosen turn", read(t, a))
	}

	if got := s.Summary(); len(got.Turns) != 1 || len(got.Undone) != 2 || got.Undone[0].Label != "a2" {
		t.Errorf("summary = %+v", got)
	}

	_, _, err = s.UndoTo(99, false)
	if !errors.Is(err, ErrUnknownTurn) {
		t.Errorf("unknown turn = %v", err)
	}
}

func TestUndoToStopsAtAConflictAndForceFinishesIt(t *testing.T) {
	ws := t.TempDir()
	a, b := filepath.Join(ws, "a"), filepath.Join(ws, "b")
	write(t, a, "a0")
	write(t, b, "b0")

	s := openStore(t, ws)
	s.Begin("one")
	edit(t, s, a, "a1")
	s.Begin("two")
	edit(t, s, b, "b1")
	write(t, a, "user") // conflicts with turn one

	first := s.Summary().Turns[0].ID

	done, conflicts, err := s.UndoTo(first, false)
	if !errors.Is(err, ErrConflict) || len(done) != 1 || len(conflicts) != 1 || conflicts[0].Path != a {
		t.Fatalf("UndoTo = %d done, %v, %v", len(done), conflicts, err)
	}

	if read(t, b) != "b0" || read(t, a) != "user" {
		t.Errorf("a=%s b=%s", read(t, a), read(t, b))
	}

	_, _, err = s.UndoTo(first, true)
	if err != nil || read(t, a) != "a0" {
		t.Errorf("forced: %v, a=%s", err, read(t, a))
	}
}

func TestConflict(t *testing.T) {
	ws := t.TempDir()
	a := filepath.Join(ws, "a.txt")
	write(t, a, "orig")

	s := openStore(t, ws)
	s.Begin("p")
	edit(t, s, a, "agent")
	write(t, a, "user")

	_, conflicts, err := s.Undo(false)
	if !errors.Is(err, ErrConflict) || len(conflicts) != 1 || read(t, a) != "user" {
		t.Fatalf("Undo = %v, %v; file %s", conflicts, err, read(t, a))
	}

	_, _, err = s.Undo(true)
	if err != nil || read(t, a) != "orig" {
		t.Errorf("forced undo: %v, file %s", err, read(t, a))
	}
}

func TestForcedUndoPreservesUserContent(t *testing.T) {
	ws := t.TempDir()
	p := filepath.Join(ws, "file")
	write(t, p, "A")

	s := openStore(t, ws)
	s.Begin("edit")
	edit(t, s, p, "B")
	write(t, p, "C")

	_, _, err := s.Undo(true)
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = s.Redo(false)
	if err != nil {
		t.Fatal(err)
	}

	if got := read(t, p); got != "C" {
		t.Fatalf("redo = %q", got)
	}
}

func TestPersistsAcrossOpen(t *testing.T) {
	ws, dir := t.TempDir(), t.TempDir()
	a := filepath.Join(ws, "a.txt")

	err := os.WriteFile(a, []byte("orig"), 0o755) //nolint:gosec // the mode is what the test keeps
	if err != nil {
		t.Fatal(err)
	}

	s, err := Open(dir, ws)
	if err != nil {
		t.Fatal(err)
	}

	s.Begin("p")
	edit(t, s, a, "new")

	again, err := Open(dir, ws)
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = again.Undo(false)
	if err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(a)
	if err != nil {
		t.Fatal(err)
	}

	if read(t, a) != "orig" || info.Mode().Perm() != 0o755 {
		t.Errorf("restored %s mode %v", read(t, a), info.Mode())
	}
}

func TestDeletedExecutableRestoresMode(t *testing.T) {
	ws := t.TempDir()
	p := filepath.Join(ws, "executable")
	write(t, p, "program")

	err := os.Chmod(p, 0o755) //nolint:gosec // the mode is what the test keeps
	if err != nil {
		t.Fatal(err)
	}

	s := openStore(t, ws)
	s.Begin("delete")

	turn, err := s.Before(p)
	if err != nil {
		t.Fatal(err)
	}

	err = os.Remove(p)
	if err != nil {
		t.Fatal(err)
	}

	err = s.After(turn, p)
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = s.Undo(false)
	if err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}

	if info.Mode().Perm() != 0o755 {
		t.Fatalf("mode = %v", info.Mode())
	}
}
