package routing

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/8-six/piglin/extensions/pig-kit/atomicfile"
)

func TestSaveRule_KeepsTheOtherKeys(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "new", "settings.json")

	err := errors.Join(
		os.Mkdir(filepath.Dir(path), 0o700),
		os.WriteFile(path, []byte(`{"read":false,"later":1,"routing":{"zdr":true}}`), 0o600),
		SaveRule(path, "a/b:floor", Rule{Order: []string{"x"}}),
	)
	if err != nil {
		t.Fatal(err)
	}

	got, err := Load(path)
	rule := got.For("a/b")

	if err != nil || got.Reads() || !got.Any() || rule.ZDR == nil || len(rule.Order) != 1 {
		t.Fatalf("Load() = %+v, %v", got, err)
	}

	data, _ := os.ReadFile(path) //nolint:gosec // the test's own file
	if !strings.Contains(string(data), `"later": 1`) {
		t.Errorf("the file lost a key: %s", data)
	}

	err = SaveRule(path, "a/b", Rule{})
	if got, _ := Load(path); err != nil || len(got.Models) != 0 {
		t.Errorf("an empty rule stays: %+v, %v", got, err)
	}
}

func TestSaveRule_LeavesABrokenFileAlone(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "settings.json")

	err := os.WriteFile(path, []byte("{"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	err = SaveRule(path, "", Rule{})

	data, _ := os.ReadFile(path) //nolint:gosec // the test's own file
	if !errors.Is(err, atomicfile.ErrBroken) || string(data) != "{" {
		t.Errorf("err = %v, file = %q", err, data)
	}
}

func TestLoad_AMissingFileIsTheDefaults(t *testing.T) {
	t.Parallel()

	got, err := Load(filepath.Join(t.TempDir(), "none"))
	if err != nil || got.Any() || !got.Reads() || !got.Warns() || got.Low() != DefaultLowBalance {
		t.Errorf("Load() = %+v, %v", got, err)
	}
}
