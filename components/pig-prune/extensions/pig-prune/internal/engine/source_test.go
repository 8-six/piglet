package engine

import (
	"path/filepath"
	"testing"
)

func TestSource_ReloadsAndRefreshes(t *testing.T) {
	file := filepath.Join(t.TempDir(), "prune.json")

	var src source

	src.use([]string{file})

	if got := src.get(); got.Gate.Horizon != 10 {
		t.Fatalf("default source = %+v", got)
	}

	writeTestFile(t, file, `{"gate":{"horizon":15}}`)

	if got := src.get(); got.Gate.Horizon != 15 {
		t.Fatalf("refreshed = %+v", got)
	}

	writeTestFile(t, file, `{"gate":{"horizon":16}}`)

	err := src.reload()
	if err != nil {
		t.Fatal(err)
	}

	if got := src.get(); got.Gate.Horizon != 16 {
		t.Fatalf("reloaded = %+v", got)
	}

	writeTestFile(t, file, `{"bad":1}`)

	err = src.reload()
	if err == nil {
		t.Fatal("unknown key should be reported")
	}

	if keys := src.unknownKeys(); len(keys) != 1 || keys[0] != "bad" {
		t.Fatalf("unknown keys = %v", keys)
	}

	if len(src.errors()) == 0 || src.failure() == nil {
		t.Fatalf("errors = %v failure = %v", src.errors(), src.failure())
	}
}

func TestSettingsPaths_AreGlobalThenProject(t *testing.T) {
	base := t.TempDir()
	if got := GlobalPath(base); got != filepath.Join(base, "pig-prune", "prune.json") {
		t.Fatalf("global path = %q", got)
	}

	cwd := filepath.Join(base, "work")

	want := filepath.Join(cwd, ".pi", "pig-prune.json")
	if got := ProjectPath(cwd); got != want {
		t.Fatalf("project path = %q", got)
	}

	writeTestFile(t, want, `{}`)

	if got := settingsPaths(base, cwd); len(got) != 2 {
		t.Fatalf("paths = %v", got)
	}
}
