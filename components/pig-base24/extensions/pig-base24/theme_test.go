package pigbase24

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestThemes_ParsesEveryEmbeddedScheme guards the embedded folder: upstream ships the Base24 schemes as YAML, and a
// parser or embed pattern that reads none of them leaves the theme picker with only the built-in themes.
func TestThemes_ParsesEveryEmbeddedScheme(t *testing.T) {
	t.Parallel()

	themes, errs := Themes()
	if len(errs) != 0 {
		t.Fatalf("Themes() errors = %v, want none", errs)
	}

	files, err := schemes.ReadDir("schemes")
	if err != nil {
		t.Fatal(err)
	}

	yamlFiles := 0

	for _, file := range files {
		if file.Name() != "LICENSE" {
			yamlFiles++
		}
	}

	if len(themes) != yamlFiles {
		t.Fatalf("len(Themes()) = %d, want %d (one per scheme file)", len(themes), yamlFiles)
	}

	i := slices.IndexFunc(themes, func(th Theme) bool { return th.ID == Prefix+"catppuccin-mocha" })
	if i < 0 {
		t.Fatalf("Themes() has no %scatppuccin-mocha", Prefix)
	}

	// Values from tinted-theming/schemes base24/catppuccin-mocha.yaml.
	mocha := themes[i]
	if mocha.Name != "Catppuccin Mocha" || !mocha.Dark || len(mocha.Swatch) != 8 || mocha.Swatch[0] != "#f38ba8" {
		t.Errorf("catppuccin-mocha = {Name: %q, Dark: %v, Swatch: %v}, want {Catppuccin Mocha, true, [#f38ba8 ...]}",
			mocha.Name, mocha.Dark, mocha.Swatch)
	}
}

// BenchmarkThemes measures parsing every embedded Base24 scheme.
func BenchmarkThemes(b *testing.B) {
	if _, errs := Themes(); len(errs) != 0 {
		b.Fatal(errs)
	}

	for b.Loop() {
		_, _ = Themes()
	}
}

func TestWrite_TouchesOnlyWhatChanged(t *testing.T) {
	t.Parallel()

	dir := Dir(t.TempDir())
	themes := []Theme{{ID: Prefix + "one", Name: "One", Author: "Ann (https://example.test)", Dark: true}}

	paths, err := Write(dir, themes)
	if err != nil || len(paths) != 1 || paths[0] != filepath.Join(dir, Prefix+"one.json") {
		t.Fatalf("Write = %v, %v", paths, err)
	}

	old := time.Now().Add(-time.Hour)

	err = os.Chtimes(paths[0], old, old)
	if err != nil {
		t.Fatal(err)
	}

	_, err = Write(dir, themes)
	if err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(paths[0])
	if err != nil || !info.ModTime().Before(time.Now().Add(-time.Minute)) {
		t.Fatalf("an unchanged theme was rewritten: %v", err)
	}

	index, err := os.ReadFile(filepath.Join(dir, indexFile)) //nolint:gosec // a file the test wrote
	if err != nil || !strings.Contains(string(index), `"author":"Ann"`) {
		t.Fatalf("index = %s, %v", index, err)
	}
}

func TestShortAuthor_DropsLinks(t *testing.T) {
	t.Parallel()

	for in, want := range map[string]string{
		"Ann (https://example.test)":      "Ann",
		"https://github.com/bob/base16-x": "bob",
		"Cy":                              "Cy",
	} {
		if got := shortAuthor(in); got != want {
			t.Errorf("shortAuthor(%q) = %q, want %q", in, got, want)
		}
	}
}
