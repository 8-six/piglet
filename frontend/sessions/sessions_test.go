package sessions

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeSession(t *testing.T, dir, name, body string, mtime time.Time) string {
	t.Helper()

	path := filepath.Join(dir, name)

	err := os.WriteFile(path, []byte(body), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	if !mtime.IsZero() {
		err = os.Chtimes(path, mtime, mtime)
		if err != nil {
			t.Fatal(err)
		}
	}

	return path
}

func TestListReadsFixturesNewestFirstAndAddsTheCurrentEmptySession(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()

	b := writeSession(t, dir, "b.jsonl",
		`{"type":"session","version":3,"id":"b","timestamp":"2026-12-15T10:00:00Z","cwd":"/work"}`+"\n"+
			`{"type":"session_info","id":"n","timestamp":"2026-12-15T10:05:00Z","name":"  Beta  "}`+"\n"+
			`{"type":"message","id":"m","timestamp":"2026-12-15T10:06:00Z","message":{"role":"user","content":"hello"}}`+"\n",
		time.Time{})
	a := writeSession(t, dir, "a.jsonl",
		`{"type":"session","version":3,"id":"a","timestamp":"2026-12-15T10:00:00Z","cwd":"/work"}`+"\n"+
			`{"type":"message","id":"m","timestamp":"2026-12-15T10:06:00Z","message":{"role":"user","content":[`+
			`{"type":"text","text":"  first line  "},{"type":"text","text":"\nsecond line"}]}}`+"\n",
		time.Time{})
	c := writeSession(t, dir, "c.jsonl",
		`{"type":"session","version":3,"id":"c","timestamp":"2026-12-15T09:00:00Z","cwd":"/work"}`+"\n"+
			`{"type":"session_info","id":"n","timestamp":"2026-12-15T09:10:00Z","name":"Old"}`+"\n"+
			"{not json\n"+
			`{"type":"session_info","id":"n","timestamp":"2026-12-15T09:20:00Z","name":""}`+"\n"+
			`{"type":"message","id":"m","timestamp":"2026-12-15T09:30:00Z",`+
			`"message":{"role":"user","content":"  user text\nsecond  "}}`+"\n",
		time.Time{})
	d := writeSession(t, dir, "d.jsonl",
		`{"type":"session","version":3,"id":"d","timestamp":"2026-12-15T08:00:00Z","cwd":"/work"}`+"\n",
		time.Time{})
	f := writeSession(t, dir, "f.jsonl",
		`{"type":"session","version":3,"id":"f","timestamp":"2026-12-15T07:00:00Z","cwd":"/work"}`+"\n"+
			`{"type":"session_info","id":"n","timestamp":"2026-12-15T07:01:00Z","name":"Kept"}`+"\n"+
			`{"type":"session_info","id":"n","timestamp":"2026-12-15T07:02:00Z","name":5}`+"\n",
		time.Time{})
	eMtime := time.Date(2026, 12, 14, 6, 0, 0, 0, time.UTC)
	e := writeSession(t, dir, "e.jsonl",
		`{"type":"session","version":3,"id":"e","cwd":"/work"}`+"\n"+
			`{"type":"message","id":"m","message":{"role":"user","content":"  spaced title  \nrest"}}`+"\n",
		eMtime)

	writeSession(t, dir, "badtype.jsonl", `{"type":"message","timestamp":"2026-12-15T11:00:00Z"}`+"\n", time.Time{})
	writeSession(t, dir, "badheader.jsonl", "{not json\n", time.Time{})
	writeSession(t, dir, "empty.jsonl", "", time.Time{})
	writeSession(t, dir, "notes.txt", `{"type":"session","id":"txt"}`, time.Time{})

	err := os.Mkdir(filepath.Join(dir, "dir.jsonl"), 0o750)
	if err != nil {
		t.Fatal(err)
	}

	writeSession(t, filepath.Join(dir, "dir.jsonl"), "inner.jsonl",
		`{"type":"session","id":"inner","timestamp":"2026-12-15T11:00:00Z"}`+"\n", time.Time{})

	current := filepath.Join(dir, "current.jsonl")
	rows := (&Reader{}).List(dir, current, "  Current Work  ", now)

	want := []struct {
		path  string
		id    string
		title string
		mod   time.Time
	}{
		{current, "", "Current Work", now},
		{b, "b", "Beta", time.Date(2026, 12, 15, 10, 6, 0, 0, time.UTC)},
		{a, "a", "first line", time.Date(2026, 12, 15, 10, 6, 0, 0, time.UTC)},
		{c, "c", "user text", time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC)},
		{d, "d", emptyTitle, time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC)},
		{f, "f", "Kept", time.Date(2026, 12, 15, 7, 2, 0, 0, time.UTC)},
		{e, "e", "spaced title", eMtime},
	}

	if len(rows) != len(want) {
		t.Fatalf("rows = %+v, want %d", rows, len(want))
	}

	for i, w := range want {
		row := rows[i]
		if row.Path != w.path || row.ID != w.id || row.Title != w.title || !row.Modified.Equal(w.mod) {
			t.Errorf("row %d = %+v, want path %s id %q title %q modified %v", i, row, w.path, w.id, w.title, w.mod)
		}

		if row.Current != (i == 0) {
			t.Errorf("row %d current = %v, want %v", i, row.Current, i == 0)
		}
	}
}

func TestListMarksAnExistingCurrentSessionInPlace(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	b := writeSession(t, dir, "b.jsonl",
		writeHeader("b", "2026-12-15T10:00:00Z")+
			`{"type":"session_info","id":"n","timestamp":"2026-12-15T10:05:00Z","name":"Beta"}`+"\n",
		time.Time{})
	writeSession(t, dir, "a.jsonl", writeHeader("a", "2026-12-15T09:00:00Z"), time.Time{})

	rows := (&Reader{}).List(dir, b, "Ignored", now)

	if len(rows) != 2 || rows[0].Path != b || !rows[0].Current || rows[0].Title != "Beta" {
		t.Fatalf("rows = %+v, want the existing current session marked in place", rows)
	}

	if rows[1].Current {
		t.Errorf("non-current row marked current: %+v", rows[1])
	}
}

func TestListCacheUsesSizeAndMtimeAndDropsGoneFiles(t *testing.T) {
	dir := t.TempDir()
	mtime := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	session := func(name string) string {
		return writeHeader("s", "2026-12-15T10:00:00Z") +
			`{"type":"session_info","id":"n","timestamp":"2026-12-15T10:00:00Z","name":"` + name + `"}` + "\n"
	}

	path := writeSession(t, dir, "s.jsonl", session("Alpha"), mtime)
	reader := &Reader{}
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

	rows := reader.List(dir, "", "", now)
	if len(rows) != 1 || rows[0].Title != "Alpha" {
		t.Fatalf("rows = %+v, want Alpha", rows)
	}

	writeSession(t, dir, "s.jsonl", session("Bravo"), mtime)

	rows = reader.List(dir, "", "", now)
	if len(rows) != 1 || rows[0].Title != "Alpha" {
		t.Fatalf("rows = %+v, want the cached Alpha", rows)
	}

	later := mtime.Add(time.Second)

	err := os.Chtimes(path, later, later)
	if err != nil {
		t.Fatal(err)
	}

	rows = reader.List(dir, "", "", now)
	if len(rows) != 1 || rows[0].Title != "Bravo" {
		t.Fatalf("rows = %+v, want Bravo after the mtime changed", rows)
	}

	err = os.Remove(path)
	if err != nil {
		t.Fatal(err)
	}

	if rows = reader.List(dir, "", "", now); len(rows) != 0 {
		t.Fatalf("rows = %+v, want none after the file was removed", rows)
	}
}

func writeHeader(id, timestamp string) string {
	return `{"type":"session","version":3,"id":"` + id + `","timestamp":"` + timestamp + `","cwd":"/work"}` + "\n"
}
