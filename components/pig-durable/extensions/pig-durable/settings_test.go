package pigdurable

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAutoResume_ReadsTheSetting(t *testing.T) {
	path := settingsPath(t.TempDir())
	if autoResume(path) {
		t.Fatal("asking is the default")
	}

	err := saveAutoResume(path)
	if err != nil || !autoResume(path) {
		t.Fatalf("after saving: %v", err)
	}
}

func TestSaveAutoResume_LeavesABrokenFileAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "durable.json")

	err := os.WriteFile(path, []byte("{broken"), settingsMode)
	if err != nil {
		t.Fatal(err)
	}

	if autoResume(path) || saveAutoResume(path) == nil {
		t.Fatal("a broken file must ask, and stay as it is")
	}

	data, err := os.ReadFile(path) //nolint:gosec // the test's own file
	if err != nil || string(data) != "{broken" {
		t.Fatalf("file = %q, %v", data, err)
	}
}
