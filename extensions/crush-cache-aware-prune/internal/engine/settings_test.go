package engine

import (
	"os"
	"path/filepath"
	"testing"
)

//nolint:cyclop // one scenario, step by step
func TestLoadMergesAndFixes(t *testing.T) {
	dir := t.TempDir()
	global, project, bad := filepath.Join(dir, "g.json"), filepath.Join(dir, "p.json"), filepath.Join(dir, "bad.json")

	writeFile(t, global, `{"contextCap":{"maxTokens":200000},"gate":{"margin":3}}`)
	writeFile(t, project, `{"contextCap":{"enabled":false},"protect":{"tools":["bash"]}}`)
	writeFile(t, bad, `{"gate":{"margin":0},"contextCap":{"maxTokens":10}}`)

	s, err := load(global, project, filepath.Join(dir, "missing.json"))
	if err != nil {
		t.Fatal(err)
	}

	if s.ContextCap.MaxTokens != 200_000 || s.ContextCap.Enabled || s.Gate.Margin != 3 || s.Gate.Horizon != 10 ||
		!s.Enabled {
		t.Errorf("merge: %+v", s)
	}

	if tools := s.protectedTools(); !tools["bash"] || !tools["edit"] {
		t.Error("configured tools add to the defaults")
	}

	s, err = load(bad)
	if err != nil || s.Gate.Margin != 2 || s.ContextCap.MaxTokens != 350_000 {
		t.Errorf("fix: %+v %v", s, err)
	}

	writeFile(t, bad, `{`)

	_, err = load(bad, global)
	if err == nil {
		t.Error("broken JSON must be reported")
	}
}

func TestSourceRereadsAChangedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prune.json")

	var src source

	src.use([]string{path})

	if !src.get().Enabled {
		t.Fatal("defaults apply without a file")
	}

	writeFile(t, path, `{"enabled":false,"gate":{"horizon":3}}`)

	if got := src.get(); got.Enabled || got.Gate.Horizon != 3 {
		t.Errorf("a changed file is read again: %+v", got)
	}
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()

	err := os.WriteFile(path, []byte(body), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

func TestProjectPathIsTheWorkspaceFileSettingsReadLast(t *testing.T) {
	paths := settingsPaths("/agent", "/work")

	want := "/work/.pi/crush-cache-aware-prune.json"
	if len(paths) != 2 || paths[1] != ProjectPath("/work") || ProjectPath("/work") != want {
		t.Errorf("paths = %v, want the project file read last", paths)
	}
}

func TestProjectPathKeepsTheFileOfTheOldNameUntilTheNewOneExists(t *testing.T) {
	cwd := t.TempDir()
	dir := filepath.Join(cwd, ".pi")

	err := os.MkdirAll(dir, 0o750)
	if err != nil {
		t.Fatal(err)
	}

	writeFile(t, filepath.Join(dir, "crush-prune.json"), "{}")

	if got := ProjectPath(cwd); filepath.Base(got) != "crush-prune.json" {
		t.Errorf("with only the old file: %s", got)
	}

	writeFile(t, filepath.Join(dir, "crush-cache-aware-prune.json"), "{}")

	if got := ProjectPath(cwd); filepath.Base(got) != "crush-cache-aware-prune.json" {
		t.Errorf("with both files: %s", got)
	}
}
