package sessions

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

const header = `{"type":"session","id":"s1","timestamp":"2026-01-01T00:00:00Z"}` + "\n"

func write(t *testing.T, path, content string) {
	t.Helper()

	err := os.WriteFile(path, []byte(content), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

func TestAge_ShortForms(t *testing.T) {
	now := time.Unix(1<<30, 0)

	for d, want := range map[time.Duration]string{
		time.Second: "now", 5 * time.Minute: "5m", 3 * time.Hour: "3h", 3 * day: "3d", 3 * week: "3w",
	} {
		if got := Age(now, now.Add(-d)); got != want {
			t.Errorf("Age(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestReader_ListReadsTitlesNewestFirst(t *testing.T) {
	dir := t.TempDir()
	named := filepath.Join(dir, "a.jsonl")
	write(t, named, header+`{"type":"session_info","name":" Named ","timestamp":"2026-03-01T00:00:00Z"}`+"\n")

	first := filepath.Join(dir, "b.jsonl")
	write(t, first, header+
		`{"type":"message","message":{"role":"user","content":[{"type":"text","text":"do it\nnow"}]}}`+"\n"+
		"not json\n")

	write(t, filepath.Join(dir, "c.jsonl"), "{}\n")
	write(t, filepath.Join(dir, "d.txt"), header)

	var r Reader

	rows := r.List(dir, first, "", time.Now())
	if len(rows) != 2 || rows[0].Title != "Named" || rows[1].Title != "do it" || !rows[1].Current || rows[0].ID != "s1" {
		t.Fatalf("rows = %+v", rows)
	}

	err := os.Remove(named)
	if err != nil {
		t.Fatal(err)
	}

	if rows = r.List(dir, "", "", time.Now()); len(rows) != 1 || len(r.cache) != 2 {
		t.Errorf("rows = %+v, %d cached", rows, len(r.cache))
	}
}

func TestReader_ListShowsAnUnsavedCurrentSession(t *testing.T) {
	var r Reader

	rows := r.List(filepath.Join(t.TempDir(), "none"), "/x.jsonl", "", time.Now())
	if len(rows) != 1 || !rows[0].Current || rows[0].Title != emptyTitle {
		t.Errorf("rows = %+v", rows)
	}
}
