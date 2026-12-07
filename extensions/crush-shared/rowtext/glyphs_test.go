package rowtext

import (
	"testing"
	"unicode/utf8"
)

func TestGlyphsAreOneRuneEach(t *testing.T) {
	for _, glyph := range []string{
		GlyphDone, GlyphCurrent, GlyphPending, GlyphOn, GlyphOff, GlyphModel, GlyphError, GlyphSeparator,
		GlyphBullet, GlyphRule, GlyphEllipsis, GlyphTimes, GlyphDiagonal, GlyphFocus,
	} {
		if utf8.RuneCountInString(glyph) != 1 {
			t.Errorf("glyph %q is not one rune", glyph)
		}
	}
}
