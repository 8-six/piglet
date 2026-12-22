package livefile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPath_NeedsBothParts(t *testing.T) {
	if Path("", "s") != "" || Path("d", "") != "" {
		t.Error("a path was made from nothing")
	}

	got := Path("d", "s")
	if !strings.HasPrefix(got, filepath.Join("d", "truffle", "live")) || got == Path("d", "t") {
		t.Errorf("path = %q", got)
	}
}

func TestReader_ReadReportsOnlyChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "live.json")

	var r Reader

	if _, changed := r.Read(path); changed {
		t.Error("a missing file changed")
	}

	err := os.WriteFile(path, []byte(`{"updatedAt":7}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []bool{true, false} {
		live, changed := r.Read(path)
		if live.UpdatedAt != 7 || changed != want {
			t.Errorf("read = %+v, %v", live.UpdatedAt, changed)
		}
	}

	err = os.Remove(path)
	if err != nil {
		t.Fatal(err)
	}

	if live, changed := r.Read(path); live.UpdatedAt != 0 || !changed {
		t.Errorf("removed = %v, %v", live.UpdatedAt, changed)
	}
}
