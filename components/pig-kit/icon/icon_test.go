package icon

import (
	"testing"
	"unicode/utf8"
)

// pick picks a set for one test; the tests of this package run one after another.
func pick(t *testing.T, set string) {
	t.Helper()
	Use(set)
	t.Cleanup(func() { Use(None) })
}

func TestString_IsOneCellInEverySet(t *testing.T) {
	for _, set := range Sets() {
		pick(t, set)

		for i := range count {
			if n := utf8.RuneCountInString(i.String()); n > 1 || n == 0 && i <= Prompt {
				t.Errorf("%s: icon %d = %q; want one cell", set, i, i)
			}
		}
	}
}

func TestString_KeepsThePromiseOfItsSet(t *testing.T) {
	pick(t, ASCII)

	for i := range count {
		if glyph := i.String(); glyph != "" && (glyph[0] <= ' ' || glyph[0] > '~') {
			t.Errorf("ascii: icon %d = %q; want printable ASCII", i, glyph)
		}
	}

	Use(None)

	for i := Prompt + 1; i < count; i++ {
		if glyph := i.String(); glyph != "" {
			t.Errorf("none: icon %d = %q; want no picture", i, glyph)
		}
	}
}

func TestUse_AnUnknownSetHasNoPictures(t *testing.T) {
	pick(t, "emoji")

	if Set() != None || Folder.Lead() != "" || Done.Lead() != "✓ " {
		t.Errorf("set = %q, folder = %q, done = %q", Set(), Folder.Lead(), Done.Lead())
	}
}
