package crushbase24

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestThemesAreSortedByNameAndUnique(t *testing.T) {
	themes, errs := Themes()
	if len(errs) != 0 {
		t.Fatalf("schemes that do not parse: %v", errs)
	}

	if len(themes) < 100 {
		t.Fatalf("%d themes, want every embedded scheme", len(themes))
	}

	ids := map[string]bool{}

	for _, theme := range themes {
		if !strings.HasPrefix(theme.ID, Prefix) || ids[theme.ID] {
			t.Errorf("theme ID %q is not unique or lacks %q", theme.ID, Prefix)
		}

		ids[theme.ID] = true
	}

	sorted := slices.IsSortedFunc(themes, func(a, b Theme) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	if !sorted {
		t.Error("themes are not sorted by name")
	}
}

// TestExportThemes writes the themes into $PIG_CRUSH_THEMES for the frontend's tests (`just test` sets it).
func TestExportThemes(t *testing.T) {
	dir := os.Getenv("PIG_CRUSH_THEMES")
	if dir == "" {
		t.Skip("PIG_CRUSH_THEMES is not set")
	}

	themes, _ := Themes()

	paths, err := Write(dir, themes)
	if err != nil || len(paths) != len(themes) {
		t.Fatalf("Write = %d paths, %v, want %d", len(paths), err, len(themes))
	}
}

func TestThePigCrushDarkSchemeIsBundled(t *testing.T) {
	themes, _ := Themes()

	for _, theme := range themes {
		if strings.Contains(strings.ToLower(theme.Name), "pig-crush") {
			return
		}
	}

	t.Error("no pig-crush theme among the bundled schemes")
}
