package sidebar

import (
	"os"
	"path/filepath"
	"testing"
)

func writeLive(t *testing.T, path, text string) {
	t.Helper()

	err := os.WriteFile(path, []byte(text), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

func TestReaderToleratesMissingAndPartialFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "live.json")

	var reader Reader

	if live, changed := reader.Read(path); changed || live.Quota != nil {
		t.Fatalf("missing file: live=%+v changed=%v", live, changed)
	}

	writeLive(t, path, `{"mcps":[{"name":"fs","tools":2}]}`)

	live, changed := reader.Read(path)
	if !changed || len(live.MCPs) != 1 || live.Quota != nil || len(live.Skills) != 0 {
		t.Fatalf("partial file: live=%+v changed=%v", live, changed)
	}

	if _, changed := reader.Read(path); changed {
		t.Error("unchanged file reported as changed")
	}

	writeLive(t, path, `{"mcps": [`)

	if live, changed := reader.Read(path); !changed || len(live.MCPs) != 0 {
		t.Errorf("broken file: live=%+v changed=%v", live, changed)
	}
}

func TestReaderReportsRemoval(t *testing.T) {
	path := filepath.Join(t.TempDir(), "live.json")
	writeLive(t, path, `{}`)

	var reader Reader

	reader.Read(path)

	err := os.Remove(path)
	if err != nil {
		t.Fatal(err)
	}

	if _, changed := reader.Read(path); !changed {
		t.Error("removing the file is a change")
	}

	if _, changed := reader.Read(path); changed {
		t.Error("a file that stays missing is not a change")
	}
}

func TestPath(t *testing.T) {
	if Path("", "s.jsonl") != "" || Path("/agent", "") != "" {
		t.Error("an unknown directory or session must give no path")
	}

	a, b := Path("/agent", "a.jsonl"), Path("/agent", "b.jsonl")
	if a == b || filepath.Dir(a) != "/agent/pig-crush/live" {
		t.Errorf("paths %q, %q", a, b)
	}

	// The crush extension writes to this path (extensions/crush TestLivePath pins the same value).
	if got, want := Path("/agent", "/s/a.jsonl"), "/agent/pig-crush/live/97b4892a2cfd3e40.json"; got != want {
		t.Errorf("Path = %q, want %q", got, want)
	}
}
