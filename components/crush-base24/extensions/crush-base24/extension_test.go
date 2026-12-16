package crushbase24

import (
	"slices"
	"testing"
)

// TestThemesParsesEveryEmbeddedScheme guards the embedded folder: upstream ships the Base24 schemes as YAML, and a
// parser or embed pattern that reads none of them leaves the theme picker with only the built-in themes.
func TestThemesParsesEveryEmbeddedScheme(t *testing.T) {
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
