package store

import (
	"os"
	"path/filepath"
	"testing"
)

// pigpenStore writes a store as pigpen's pig-checkpoints left it: one turn and one blob, without file modes.
func pigpenStore(t *testing.T) string {
	t.Helper()

	src := t.TempDir()
	hash := "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08" // sha256("test")

	err := os.MkdirAll(filepath.Join(src, "blobs"), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(filepath.Join(src, "blobs", hash), []byte("test"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	index := `{"next":2,"turns":[{"id":1,"label":"fix it","time":"2026-12-01T10:00:00Z",` +
		`"files":[{"path":"/work/a.go","before":"` + hash + `","after":""}]}],"redo":[]}`

	err = os.WriteFile(filepath.Join(src, "index.json"), []byte(index), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	return src
}

func TestImportCopiesAPigpenStoreThisStoreThenReads(t *testing.T) {
	src, dst := pigpenStore(t), filepath.Join(t.TempDir(), "session")

	done, err := Import(dst, src)
	if err != nil || !done {
		t.Fatalf("Import = %v, %v", done, err)
	}

	idx, err := loadIndex(dst)
	if err != nil || len(idx.Turns) != 1 || idx.Turns[0].Label != "fix it" || idx.Next != 2 {
		t.Fatalf("imported index = %+v, %v", idx, err)
	}

	_, err = os.Stat(filepath.Join(src, "index.json"))
	if err != nil {
		t.Error("the pigpen store was changed")
	}
}

func TestImportLeavesAnExistingStoreAlone(t *testing.T) {
	src, dst := pigpenStore(t), t.TempDir()

	err := os.WriteFile(filepath.Join(dst, "index.json"), []byte(`{"next":5,"turns":[],"redo":[]}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	done, err := Import(dst, src)
	if err != nil || done {
		t.Fatalf("Import over an existing store = %v, %v", done, err)
	}

	if idx, _ := loadIndex(dst); idx.Next != 5 {
		t.Errorf("the existing index was replaced: %+v", idx)
	}
}

func TestImportWithoutAPigpenStoreDoesNothing(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "session")

	done, err := Import(dst, t.TempDir())
	if err != nil || done {
		t.Fatalf("Import = %v, %v", done, err)
	}

	_, err = os.Stat(dst)
	if err == nil {
		t.Error("an empty import created the store directory")
	}
}
