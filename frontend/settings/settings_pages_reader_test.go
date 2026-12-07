package settings

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPageReaderFollowsTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.json")

	var r PageReader

	if doc := r.Read(path); len(doc) != 0 {
		t.Errorf("a missing file read as %v", doc)
	}

	err := os.WriteFile(path, []byte(`{"a":1}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	if v, _ := r.Read(path).Get("a"); v != float64(1) {
		t.Errorf("a = %v, want 1", v)
	}

	first := r.Read(path)
	first["marker"] = true

	if _, ok := r.Read(path).Get("marker"); !ok {
		t.Error("an unchanged file was parsed again")
	}

	err = os.WriteFile(path, []byte(`{"a":22}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	later := time.Now().Add(time.Minute)

	err = os.Chtimes(path, later, later)
	if err != nil {
		t.Fatal(err)
	}

	if v, _ := r.Read(path).Get("a"); v != float64(22) {
		t.Errorf("after a change a = %v, want 22", v)
	}
}
