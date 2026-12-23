package dialog

import (
	"slices"
	"testing"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

func TestHighlightRow_MarksTheFocusedOne(t *testing.T) {
	p := style.Palette{}

	if got := ansi.Strip(HighlightRow(p, "  ab", 6, true, false)); got != icon.Cursor.String()+" ab  " {
		t.Errorf("focused = %q", got)
	}

	if HighlightRow(p, "ab", 3, false, true) != "ab " || HighlightRow(p, "ab", 3, false, false) != "ab " {
		t.Error("other rows changed")
	}
}

func TestTextHelpers_PadAndWrap(t *testing.T) {
	if PadRight("a", 3) != "a  " || PadLeft("a", 3) != "  a" || PaneText(80, 1) != 74 {
		t.Error("padding is wrong")
	}

	got := Fields(style.Palette{}, "key", "aaa bbb", 4, 8, style.FgBase)
	if !slices.Equal(got, []string{"key  aaa", "     bbb"}) {
		t.Errorf("fields = %q", got)
	}

	if !slices.Equal(Wrap(style.Palette{}, style.FgBase, " abcd ", 2), []string{"ab", "cd"}) {
		t.Error("wrap is wrong")
	}

	if head, rest := splitFirstWord("aa bb cc", 5); head != "aa bb" || rest != "cc" {
		t.Errorf("split = %q, %q", head, rest)
	}
}
