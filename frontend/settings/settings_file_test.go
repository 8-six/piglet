package settings

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestReaderToleratesAndFollowsTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")

	var r Reader

	write := func(text string) {
		t.Helper()

		err := os.WriteFile(path, []byte(text), 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}

	write(`{"toolLines":25,"gitMarks":false`) // partial

	if got, _ := r.Read(path); got.ToolRows() != 10 || !got.ShowGit() {
		t.Errorf("broken file = %+v, want the defaults", got)
	}

	write(`{"toolLines":25,"gitMarks":false,"unknown":1}`)

	got, changed := r.Read(path)
	if !changed || got.ToolRows() != 25 || got.ShowGit() {
		t.Errorf("file = %+v, %v", got, changed)
	}

	if _, again := r.Read(path); again {
		t.Error("an unchanged file reported a change")
	}

	err := os.Remove(path)
	if err != nil {
		t.Fatal(err)
	}

	if got, changed := r.Read(path); !changed || got.ToolRows() != 10 {
		t.Errorf("removed file = %+v, %v, want the defaults and a change", got, changed)
	}
}

func TestReaderMissingFileIsDefaults(t *testing.T) {
	var r Reader

	if got, changed := r.Read(filepath.Join(t.TempDir(), "none.json")); changed || got.ToolRows() != 10 {
		t.Errorf("missing file = %+v, %v", got, changed)
	}
}

func TestPathIsUnderThePigCrushDirectory(t *testing.T) {
	if got := Path(""); got != "" {
		t.Errorf("Path of no directory = %q, want empty", got)
	}

	if got, want := Path("/a"), filepath.Join("/a", "pig-crush", "settings.json"); got != want {
		t.Errorf("Path = %q, want %q", got, want)
	}
}

func TestWriteThenLoadKeepsTheValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "deep", "settings.json")

	err := Write(path, Settings{ToolLines: 33, Sidebar: SidebarNever})
	if err != nil {
		t.Fatal(err)
	}

	if got := Load(path); got.ToolLines != 33 || got.Sidebar != SidebarNever {
		t.Errorf("Load = %+v", got)
	}

	_, err = os.Stat(path + ".tmp")
	if !os.IsNotExist(err) {
		t.Errorf("the temporary file stayed: %v", err)
	}
}

func TestPinnedModelsSurviveARewrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pig-crush", "settings.json")

	cfg := Load(path)
	cfg.PinnedModels = []string{"openai/mini", "zeta/big"}

	err := Write(path, cfg)
	if err != nil {
		t.Fatal(err)
	}

	if got := Load(path).PinnedModels; !slices.Equal(got, cfg.PinnedModels) {
		t.Errorf("pins after a reload = %v, want %v", got, cfg.PinnedModels)
	}
}
