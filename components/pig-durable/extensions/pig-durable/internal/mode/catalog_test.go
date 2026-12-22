package mode

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDirs_UserFirstThenProject(t *testing.T) {
	got := Dirs("/a", "/w")
	if len(got) != 3 || got[0] != filepath.Join("/a", "agents") || Dirs("", "") != nil {
		t.Errorf("dirs = %v", got)
	}
}

func TestLoad_CollectsBadFilesAndHidesDisabled(t *testing.T) {
	dir := t.TempDir()

	for name, body := range map[string]string{
		"Zed.md":   "---\nmode: primary\n---\nx",
		"off.md":   "---\nenabled: false\n---\n",
		"bad.md":   "---\nmode: nope\n---\n",
		"skip.txt": "---\nmode: nope\n---\n",
	} {
		err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}

	c, err := Load(dir, filepath.Join(dir, "missing"))
	if err == nil {
		t.Error("the bad file was not reported")
	}

	if _, ok := c.Get("zed "); !ok {
		t.Error("zed is missing")
	}

	if _, ok := c.Get("off"); ok {
		t.Error("a disabled mode was returned")
	}

	all := c.All()
	if all[len(all)-1].Name != "Zed" || len(c.Primaries()) == 0 || len(c.Subagents()) == 0 {
		t.Errorf("modes = %v", all)
	}
}
