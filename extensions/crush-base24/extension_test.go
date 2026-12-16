package crushbase24

import "testing"

// BenchmarkThemes measures parsing every embedded Base24 scheme.
func BenchmarkThemes(b *testing.B) {
	if _, errs := Themes(); len(errs) != 0 {
		b.Fatal(errs)
	}

	for b.Loop() {
		_, _ = Themes()
	}
}
