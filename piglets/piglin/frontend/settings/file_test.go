package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReader_ReadReportsOnlyChanges(t *testing.T) {
	path := Path(t.TempDir())

	var r Reader

	if _, changed := r.Read(path); changed || Path("") != "" {
		t.Error("a missing file changed")
	}

	err := Write(path, Settings{ToolLines: 7})
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []bool{true, false} {
		got, changed := r.Read(path)
		if got.ToolLines != 7 || changed != want {
			t.Errorf("read = %d, %v", got.ToolLines, changed)
		}
	}

	if Load(path).ToolLines != 7 {
		t.Error("load differs")
	}

	err = os.Remove(path)
	if err != nil {
		t.Fatal(err)
	}

	if _, changed := r.Read(path); !changed {
		t.Error("removal is not a change")
	}
}

func TestWrite_FailsUnderAFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "f")

	err := os.WriteFile(file, nil, fileMode)
	if err != nil {
		t.Fatal(err)
	}

	if Write(filepath.Join(file, "s.json"), Settings{}) == nil {
		t.Error("wrote under a file")
	}
}

func TestPageReader_ReadsAgainWhenTheFileChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.json")

	var r PageReader

	for _, want := range []float64{1, 22} {
		err := WriteDoc(path, Doc{"n": want})
		if err != nil {
			t.Fatal(err)
		}

		for range 2 {
			if got := r.Read(path)["n"]; got != want {
				t.Errorf("n = %v, want %v", got, want)
			}
		}
	}

	err := os.Remove(path)
	if err != nil {
		t.Fatal(err)
	}

	if len(r.Read(path)) != 0 {
		t.Error("a removed file still reads")
	}
}

func TestWrite_RefusesABrokenFileAndKeepsUnknownKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")

	for _, tc := range []struct {
		text, want string
		ok         bool
	}{
		{text: `{"toolLines": 5,}`, want: `{"toolLines": 5,}`},
		{text: `{"mine": 1, "toolLines": 5}`, want: `"mine": 1`, ok: true},
	} {
		err := os.WriteFile(path, []byte(tc.text), 0o600)
		if err != nil {
			t.Fatal(err)
		}

		err = Write(path, Settings{})

		data, readErr := os.ReadFile(path) //nolint:gosec // the test's own file
		if readErr != nil || (err == nil) != tc.ok || !strings.Contains(string(data), tc.want) {
			t.Fatalf("Write over %q = %v; file %q", tc.text, err, data)
		}
	}
}
