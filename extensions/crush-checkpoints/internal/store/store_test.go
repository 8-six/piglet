package store

import (
	"path/filepath"
	"testing"
)

func TestReopenedStoreKeepsItsTurns(t *testing.T) {
	ws := t.TempDir()
	dir := filepath.Join(t.TempDir(), "store")
	file := filepath.Join(ws, "a.txt")
	write(t, file, "before")

	s, err := Open(dir, ws)
	if err != nil {
		t.Fatal(err)
	}

	if len(s.Summary().Turns) != 0 {
		t.Fatal("new store has turns")
	}

	s.Begin("change a")
	edit(t, s, file, "after")

	err = s.Close()
	if err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(dir, ws)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = reopened.Close() })

	turns := reopened.Summary().Turns
	if len(turns) != 1 || turns[0].Label != "change a" {
		t.Fatalf("turns after reopen = %+v", turns)
	}

	_, _, err = reopened.Undo(false)
	if err != nil {
		t.Fatal(err)
	}

	if got := read(t, file); got != "before" {
		t.Errorf("file after undo = %q, want before", got)
	}
}
