package crushcheckpoints

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func writeConfig(t *testing.T, path, body string) {
	t.Helper()

	err := os.MkdirAll(filepath.Dir(path), 0o750)
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(path, []byte(body), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

func TestLoad(t *testing.T) {
	agent, cwd := t.TempDir(), t.TempDir()

	got, err := loadConfig(agent, cwd)
	if err != nil || !got.Enabled || !slices.Equal(got.Tools, []string{"edit", "write"}) {
		t.Fatalf("defaults = %+v, %v", got, err)
	}

	writeConfig(t, globalPath(agent), `{"enabled": true, "tools": ["edit"]}`)
	writeConfig(t, projectPath(cwd), `{"enabled": false, "tools": ["bash"]}`)

	got, err = loadConfig(agent, cwd)
	if err != nil || got.Enabled || !slices.Equal(got.Tools, []string{"edit"}) {
		t.Errorf("a workspace turns it off but cannot change tools: %+v, %v", got, err)
	}
}

func TestLoadSkipsABrokenFile(t *testing.T) {
	agent, cwd := t.TempDir(), t.TempDir()
	writeConfig(t, globalPath(agent), `{broken`)
	writeConfig(t, projectPath(cwd), `{"enabled": false}`)

	got, err := loadConfig(agent, cwd)
	if err == nil {
		t.Error("the broken file is reported")
	}

	if got.Enabled || len(got.Tools) != 2 {
		t.Errorf("the good file still applies: %+v", got)
	}
}
