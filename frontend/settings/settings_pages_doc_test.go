package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDocGetSetUseDottedKeys(t *testing.T) {
	doc := Doc{}
	doc.Set("a.b.c", 1)
	doc.Set("a.d", "x")

	if v, ok := doc.Get("a.b.c"); !ok || v != 1 {
		t.Errorf("a.b.c = %v, %v, want 1", v, ok)
	}

	if _, ok := doc.Get("a.b.c.d"); ok {
		t.Error("a key below a number was found")
	}

	if _, ok := doc.Get("missing"); ok {
		t.Error("a missing key was found")
	}

	doc.Set("a.b.c", nil)

	if _, ok := doc.Get("a.b"); ok {
		t.Error("the emptied parent stayed")
	}

	if v, ok := doc.Get("a.d"); !ok || v != "x" {
		t.Errorf("the sibling = %v, %v, want x", v, ok)
	}
}

func TestLoadDocBrokenOrMissingIsEmpty(t *testing.T) {
	dir := t.TempDir()
	broken := filepath.Join(dir, "broken.json")

	err := os.WriteFile(broken, []byte("{nope"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{broken, filepath.Join(dir, "none.json")} {
		if doc := LoadDoc(path); doc == nil || len(doc) != 0 {
			t.Errorf("LoadDoc(%s) = %v, want an empty doc", path, doc)
		}
	}
}

func TestWriteDocRoundTripsAndLeavesNoTemporaryFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "deep", "p.json")
	doc := Doc{}
	doc.Set("x.y", "z")

	err := WriteDoc(path, doc)
	if err != nil {
		t.Fatal(err)
	}

	if v, ok := LoadDoc(path).Get("x.y"); !ok || v != "z" {
		t.Errorf("after a round trip x.y = %v, %v, want z", v, ok)
	}

	_, err = os.Stat(path + ".tmp")
	if !os.IsNotExist(err) {
		t.Errorf("the temporary file stayed: %v", err)
	}
}
