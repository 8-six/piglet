package subagent

import (
	"testing"
	"unicode/utf8"
)

func TestGlyphsAreOneRuneEach(t *testing.T) {
	for _, glyph := range []string{glyphSeparator, glyphCurrent} {
		if utf8.RuneCountInString(glyph) != 1 {
			t.Errorf("glyph %q is not one rune", glyph)
		}
	}
}
