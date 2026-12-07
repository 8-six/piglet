package store

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenRejectsATamperedIndex(t *testing.T) {
	ws := t.TempDir()
	good := strings.Repeat("a", 64)

	tests := []struct {
		name string
		body string
	}{
		{"path outside", `{"next":2,"turns":[{"id":1,"files":[{"path":"/etc/passwd","before":"","after":""}]}]}`},
		{"hash is a path", `{"next":2,"turns":[{"id":1,"files":[{"path":"` + ws + `/f","before":"../../x","after":""}]}]}`},
		{"short hash", `{"next":2,"turns":[{"id":1,"files":[{"path":"` + ws + `/f","before":"abc","after":""}]}]}`},
		{"uppercase hash", `{"next":2,"redo":[{"id":1,"files":[{"path":"` + ws + `/f","before":"` +
			strings.ToUpper(good) + `","after":""}]}]}`},
	}

	for _, tt := range tests {
		dir := t.TempDir()

		err := os.WriteFile(filepath.Join(dir, indexFile), []byte(tt.body), fileMode)
		if err != nil {
			t.Fatal(err)
		}

		_, err = Open(dir, ws)
		if !errors.Is(err, ErrIndexInvalid) {
			t.Errorf("%s: Open = %v", tt.name, err)
		}
	}
}

func TestSaveLeavesNoTemporaryFile(t *testing.T) {
	ws := t.TempDir()
	p := filepath.Join(ws, "f")
	write(t, p, "x")

	s := openStore(t, ws)
	s.Begin("p")
	edit(t, s, p, "y")

	matches, _ := filepath.Glob(filepath.Join(s.dir, "*.tmp*"))
	blobs, _ := filepath.Glob(filepath.Join(s.dir, "blobs", "*.tmp*"))

	if len(matches)+len(blobs) != 0 {
		t.Errorf("temporary files left: %v %v", matches, blobs)
	}
}

func TestTooLarge(t *testing.T) {
	ws := t.TempDir()
	p := filepath.Join(ws, "big")

	f, err := os.Create(p) //nolint:gosec // a test file
	if err != nil {
		t.Fatal(err)
	}

	err = f.Truncate(MaxFileSize + 1)
	if err != nil {
		t.Fatal(err)
	}

	_ = f.Close()

	_, err = openStore(t, ws).Before(p)
	if !errors.Is(err, ErrTooLarge) {
		t.Errorf("Before(big) = %v", err)
	}
}
