package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad_ClampsAndProjectOnlyLowers(t *testing.T) {
	dir, cwd := t.TempDir(), t.TempDir()

	if got := Load(dir, cwd); got != Defaults() {
		t.Errorf("defaults = %+v", got)
	}

	write := func(path, body string) {
		t.Helper()

		err := os.MkdirAll(filepath.Dir(path), 0o700)
		if err == nil {
			err = os.WriteFile(path, []byte(body), 0o600)
		}

		if err != nil {
			t.Fatal(err)
		}
	}
	project := filepath.Join(cwd, ".pi", "pig-background.json")

	write(GlobalPath(dir), `{"foregroundTimeout":999,"keepFinished":0,"notifyTurn":false}`)
	write(project, `{"foregroundTimeout":10}`)

	if got := Load(dir, cwd); got != (Values{ForegroundTimeout: 10, KeepFinished: 1}) {
		t.Errorf("loaded = %+v", got)
	}

	write(project, `{"foregroundTimeout":9999}`)

	if got := Load(dir, cwd); got.ForegroundTimeout != maxTimeout {
		t.Errorf("a project raised the timeout: %+v", got)
	}
}
