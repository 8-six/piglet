package ctxwindow

import (
	"slices"
	"testing"
)

func TestView_PlainKeys(t *testing.T) {
	v := opened(t)

	for key, want := range map[string]Action{"c": Copy, "r": Refresh, "q": Close} {
		if got := v.plain(key); got != want {
			t.Errorf("%q = %v", key, got)
		}
	}

	v.plain("w")
	v.plain("z")

	if v.Basis != OfContent || !v.Zoom {
		t.Error("w and z did not toggle")
	}

	v.plain("j")
	v.plain("p")

	if !v.Previewing() {
		t.Error("p did not open the preview")
	}

	v.plain("p")

	if v.Previewing() {
		t.Error("p did not go back")
	}
}

func TestWrapRunes_KeepsBlankLines(t *testing.T) {
	if !slices.Equal(wrapRunes("", 3), []string{""}) || len(wrapRunes("abcdef", 3)) != 2 {
		t.Error("wrap is wrong")
	}
}
