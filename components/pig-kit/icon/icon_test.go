package icon

import (
	"testing"
	"unicode/utf8"
)

// pick picks a set for one test; the tests of this package run one after another.
func pick(t *testing.T, set string) {
	t.Helper()
	Use(set)
	t.Cleanup(func() { Use(Unicode) })
}

func TestString_HasTheSameWidthInEverySet(t *testing.T) {
	for _, set := range Sets() {
		pick(t, set)

		for i := range count {
			want := 1
			if set == ASCII && (i == Checked || i == Unchecked) {
				want = 3
			}

			if n := utf8.RuneCountInString(i.String()); n > want || n == 0 && i <= Prompt {
				t.Errorf("%s: icon %d = %q; want %d cells", set, i, i, want)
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

	Use(Unicode)

	for _, i := range []Icon{Folder, Branch} {
		if glyph := i.String(); glyph != "" {
			t.Errorf("unicode: icon %d = %q; want no picture", i, glyph)
		}
	}
}

func TestUse_AnUnknownSetIsUnicode(t *testing.T) {
	pick(t, "emoji")

	if Set() != Unicode || Folder.Lead() != "" || Done.Lead() != "✓ " {
		t.Errorf("set = %q, folder = %q, done = %q", Set(), Folder.Lead(), Done.Lead())
	}
}
