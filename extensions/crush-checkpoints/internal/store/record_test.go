package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestUnkeepableFilesAreListedAsSkipped(t *testing.T) {
	ws, outside := t.TempDir(), t.TempDir()
	big := filepath.Join(ws, "big")

	f, err := os.Create(big) //nolint:gosec // a test file
	if err != nil {
		t.Fatal(err)
	}

	err = f.Truncate(MaxFileSize + 1)
	if err != nil {
		t.Fatal(err)
	}

	_ = f.Close()

	s := openStore(t, ws)
	s.Begin("skips")

	tests := []struct {
		name   string
		path   string
		err    error
		reason string
	}{
		{"outside", filepath.Join(outside, "x"), ErrOutsideWorkspace, "outside the workspace"},
		{"too large", big, ErrTooLarge, "too large to keep"},
		{"directory", ws, ErrOutsideWorkspace, "outside the workspace"},
	}

	for _, tt := range tests {
		_, err := s.Before(tt.path)
		if !errors.Is(err, tt.err) {
			t.Errorf("%s: Before = %v, want %v", tt.name, err, tt.err)
		}
	}

	got := s.Summary().Turns
	if len(got) != 1 || len(got[0].Files) != 0 || len(got[0].Skipped) != 3 {
		t.Fatalf("summary = %+v", got)
	}

	for i, tt := range tests {
		if got[0].Skipped[i].Path != tt.path || got[0].Skipped[i].Reason != tt.reason {
			t.Errorf("%s: skipped = %+v", tt.name, got[0].Skipped[i])
		}
	}
}

func TestToolResultLandsInTheTurnThatStartedTheCall(t *testing.T) {
	ws := t.TempDir()
	a, b := filepath.Join(ws, "a"), filepath.Join(ws, "b")
	write(t, a, "a0")
	write(t, b, "b0")

	s := openStore(t, ws)

	s.Begin("A")

	turnA, err := s.Before(a) // the call of A is running...
	if err != nil {
		t.Fatal(err)
	}

	s.Begin("B") // ...when B begins and finishes its own call

	edit(t, s, b, "b1")
	write(t, a, "a1") // the result of A arrives only now

	err = s.After(turnA, a)
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = s.UndoTo(turnA, false)
	if err != nil {
		t.Fatalf("undo of both turns: %v", err)
	}

	if read(t, a) != "a0" || read(t, b) != "b0" {
		t.Errorf("a=%s b=%s", read(t, a), read(t, b))
	}
}

func TestFailedAfterPreventsForcedUndo(t *testing.T) {
	ws := t.TempDir()
	p := filepath.Join(ws, "file")
	write(t, p, "before")

	s := openStore(t, ws)
	s.Begin("edit")

	turn, err := s.Before(p)
	if err != nil {
		t.Fatal(err)
	}

	err = os.Truncate(p, MaxFileSize+1)
	if err != nil {
		t.Fatal(err)
	}

	err = s.After(turn, p)
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("After = %v", err)
	}

	if !s.Summary().Turns[0].Files[0].Incomplete {
		t.Error("the file is not marked incomplete in the summary")
	}

	_, _, err = s.Undo(true)
	if !errors.Is(err, ErrIncomplete) {
		t.Fatalf("Undo = %v", err)
	}
}
