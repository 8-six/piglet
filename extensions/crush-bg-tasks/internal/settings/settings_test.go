package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name, global, project string
		timeout, keep         int
		notify                bool
	}{
		{"defaults", "", "", 45, 20, true},
		{"clamp", `{"foregroundTimeout":999,"keepFinished":0,"notifyTurn":false}`, "", 300, 1, false},
		{"project lowers", `{"foregroundTimeout":30}`, `{"foregroundTimeout":10,"keepFinished":200}`, 10, 20, true},
		{"project cannot raise", `{"foregroundTimeout":30}`, `{"foregroundTimeout":100}`, 30, 20, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir, cwd := t.TempDir(), t.TempDir()
			writeSettings(t, GlobalPath(dir), tt.global)
			writeSettings(t, filepath.Join(cwd, ".pi", "crush-bg-tasks.json"), tt.project)

			v := Load(dir, cwd)
			if v.ForegroundTimeout != tt.timeout || v.KeepFinished != tt.keep || v.NotifyTurn != tt.notify {
				t.Fatalf("settings = %+v", v)
			}
		})
	}
}

func writeSettings(t *testing.T, path, content string) {
	t.Helper()

	if content == "" {
		return
	}

	err := os.MkdirAll(filepath.Dir(path), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(path, []byte(content), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}
