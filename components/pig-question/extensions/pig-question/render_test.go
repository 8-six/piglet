package pigquestion

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestModel_MatchesTheGoldenView locks the ask dialog's plain layout against a golden file.
func TestModel_MatchesTheGoldenView(t *testing.T) {
	m := newModel([]question{{
		Header: "Database", Question: "Which database?",
		Options: []option{{Label: "Postgres", Description: "Relational"}},
	}})
	got := strings.Join(pad(m.view(nil, 76)), "\n") + "\n"
	path := filepath.Join("testdata", "golden", "ask.golden")

	if os.Getenv("UPDATE_GOLDEN") != "" {
		err := os.MkdirAll(filepath.Dir(path), 0o750)
		if err != nil {
			t.Fatal(err)
		}

		err = os.WriteFile(path, []byte(got), 0o600)
		if err != nil {
			t.Fatal(err)
		}

		return
	}

	want, err := os.ReadFile(path) //nolint:gosec // test data under testdata
	if err != nil {
		t.Fatalf("read %s: %v (run UPDATE_GOLDEN=1 go test -run Golden)", path, err)
	}

	if got != string(want) {
		t.Fatalf("ask golden mismatch:\n%s", got)
	}
}

func TestFooter_WrapsBetweenPairs(t *testing.T) {
	rows := footer(nil, []hint{{enterKey, "submit"}, tabsHint(), dismissHint()}, 14)
	if len(rows) != 3 || rows[0] != "enter submit" {
		t.Errorf("rows = %q", rows)
	}
}

func TestWrap_CutsAWordLongerThanALine(t *testing.T) {
	got := wrap("ab cdefgh i", 4)
	if strings.Join(got, "|") != "ab|cdef|gh i" {
		t.Errorf("wrap = %q", got)
	}
}
