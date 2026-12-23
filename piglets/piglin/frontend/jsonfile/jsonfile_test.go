package jsonfile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReader_ReadReportsOnlyChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f.json")

	var r Reader[struct{ N int }]

	if _, changed := r.Read(path); changed {
		t.Error("a missing file changed")
	}

	for content, want := range map[string]int{`{"n":7}`: 7, `{"n":`: 0} {
		err := os.WriteFile(path, []byte(content), 0o600)
		if err != nil {
			t.Fatal(err)
		}

		for _, first := range []bool{true, false} {
			if got, changed := r.Read(path); got.N != want || changed != first {
				t.Errorf("%s = %d, %v", content, got.N, changed)
			}
		}
	}

	err := os.Remove(path)
	if err != nil {
		t.Fatal(err)
	}

	if got, changed := r.Read(path); got.N != 0 || !changed {
		t.Errorf("removed = %d, %v", got.N, changed)
	}
}
