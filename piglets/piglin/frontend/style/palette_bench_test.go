package style

import "testing"

func BenchmarkPalette_Fg(b *testing.B) {
	p := Palette{Text: "#f0f0f0"}

	for b.Loop() {
		p.Fg(Text, "text")
	}
}
