package sessions

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReader_ListAllReadsEveryFolderOfTheStore(t *testing.T) {
	root := t.TempDir()
	for name, line := range map[string]string{
		"--a--": `{"type":"session","id":"a","cwd":"/a","timestamp":"2026-01-01T00:00:00Z"}`,
		"--b--": `{"type":"session","id":"b","cwd":"/b","timestamp":"2026-02-01T00:00:00Z"}`,
		"other": `{"type":"session","id":"c","timestamp":"2026-03-01T00:00:00Z"}`,
	} {
		err := os.Mkdir(filepath.Join(root, name), 0o700)
		if err != nil {
			t.Fatal(err)
		}

		write(t, filepath.Join(root, name, "s.jsonl"), line+"\n")
	}

	var r Reader

	rows := r.ListAll(filepath.Join(root, "--a--"), filepath.Join(root, "--a--", "s.jsonl"))
	if len(rows) != 2 || rows[0].ID != "b" || rows[0].Cwd != "/b" || !rows[1].Current {
		t.Errorf("rows = %+v", rows)
	}

	if rows = r.ListAll(filepath.Join(root, "other"), ""); len(rows) != 1 || rows[0].ID != "c" {
		t.Errorf("a custom directory lists %+v", rows)
	}
}
