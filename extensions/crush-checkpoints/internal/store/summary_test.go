package store

import (
	"os"
	"path/filepath"
	"testing"
)

//nolint:cyclop // one scenario, file by file
func TestSummaryDescribesEachFile(t *testing.T) {
	ws := t.TempDir()
	old, fresh, gone := filepath.Join(ws, "old"), filepath.Join(ws, "fresh"), filepath.Join(ws, "gone")
	write(t, old, "12345")
	write(t, gone, "bye")

	s := openStore(t, ws)
	s.Begin("do it")
	edit(t, s, old, "1234567890")
	edit(t, s, fresh, "new")

	turn, err := s.Before(gone)
	if err != nil {
		t.Fatal(err)
	}

	err = os.Remove(gone)
	if err != nil {
		t.Fatal(err)
	}

	err = s.After(turn, gone)
	if err != nil {
		t.Fatal(err)
	}

	got := s.Summary().Turns[0]
	want := []struct {
		path          string
		change        Change
		size          int64
		before, after string
	}{
		{old, Modified, 10, "12345", "1234567890"},
		{fresh, Created, 3, "", "new"},
		{gone, Deleted, 3, "bye", ""},
	}

	if len(got.Files) != len(want) || got.Size != 16 {
		t.Fatalf("turn = %+v", got)
	}

	for i, w := range want {
		f := got.Files[i]
		if f.Path != w.path || f.Change != w.change || f.Size != w.size || f.Incomplete {
			t.Errorf("file %d = %+v, want %+v", i, f, w)
		}

		if before, after := blobText(t, f.Before), blobText(t, f.After); before != w.before || after != w.after {
			t.Errorf("file %d contents = %q → %q, want %q → %q", i, before, after, w.before, w.after)
		}
	}
}

// blobText is the kept content at path, "" for no path.
func blobText(t *testing.T, path string) string {
	t.Helper()

	if path == "" {
		return ""
	}

	data, err := os.ReadFile(path) //nolint:gosec // a blob path the store under test gave
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}
