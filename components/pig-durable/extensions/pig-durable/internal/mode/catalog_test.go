package mode

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDirs_UserFirstThenProject(t *testing.T) {
	got, project := Dirs("/a", "/w")
	none, noProject := Dirs("", "")

	if len(got) != 1 || got[0] != filepath.Join("/a", "agents") || len(project) != 2 || none != nil || noProject != nil {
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

	c, err := Load([]string{dir, filepath.Join(dir, "missing")}, nil)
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

func TestLoad_AProjectCannotReplaceABuiltin(t *testing.T) {
	user, project := t.TempDir(), t.TempDir()

	for dir, body := range map[string]string{user: "mine", project: "theirs"} {
		err := os.WriteFile(filepath.Join(dir, "plan.md"), []byte("---\ndescription: "+body+"\n---\n"+body), 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}

	c, err := Load(nil, []string{project})
	if m, _ := c.Get("plan"); err == nil || m.Description == "theirs" {
		t.Fatalf("plan = %q, err = %v; want the built-in and an error", m.Description, err)
	}

	c, err = Load([]string{user}, nil)
	if m, _ := c.Get("plan"); err != nil || m.Description != "mine" {
		t.Fatalf("plan = %q, err = %v; want the user's", m.Description, err)
	}
}
