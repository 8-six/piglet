package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestBlobKeepsAndChecksContent(t *testing.T) {
	ws := t.TempDir()
	s := openStore(t, ws)
	path := filepath.Join(ws, "file")
	write(t, path, "hello")

	state, err := s.put(path)
	if err != nil {
		t.Fatal(err)
	}

	data, err := s.get(state.hash)
	if err != nil || string(data) != "hello" {
		t.Fatalf("get = %q, %v", data, err)
	}

	err = os.WriteFile(s.blob(state.hash), []byte("changed"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	_, err = s.get(state.hash)
	if !errors.Is(err, ErrCorrupt) {
		t.Fatalf("get corrupt = %v", err)
	}
}

func TestClearingRedoRemovesUnreferencedBlobs(t *testing.T) {
	ws := t.TempDir()
	p := filepath.Join(ws, "file")
	write(t, p, "original")

	s := openStore(t, ws)
	s.Begin("first")
	edit(t, s, p, "abandoned")

	_, _, err := s.Undo(false)
	if err != nil {
		t.Fatal(err)
	}

	s.Begin("second")

	_, err = s.Before(p)
	if err != nil {
		t.Fatal(err)
	}

	_, err = os.Stat(s.blob(hash([]byte("abandoned"))))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("abandoned blob: %v", err)
	}
}
