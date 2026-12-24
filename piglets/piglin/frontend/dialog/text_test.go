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

	if got := ansi.Strip(HighlightRow(p, "ab", 4, true, false)); got != icon.Cursor.String()+" ab  " {
		t.Errorf("focused = %q", got)
	}

	if got := ansi.Strip(HighlightRow(p, "ab", 3, false, true)); got != "  ab " {
		t.Errorf("hovered = %q", got)
	}

	if HighlightRow(p, "ab", 3, false, false) != "ab " {
		t.Error("a plain row changed")
	}
}

func TestTextHelpers_PadAndWrap(t *testing.T) {
	if PadRight("a", 3) != "a  " || PadLeft("a", 3) != "  a" || PaneText(80) != 72 {
		t.Error("padding is wrong")
	}

	got := Fields(style.Palette{}, "key", "aaa bbb", 4, 8, style.Text)
	if !slices.Equal(got, []string{"key  aaa", "     bbb"}) {
		t.Errorf("fields = %q", got)
	}

	if !slices.Equal(Wrap(style.Palette{}, style.Text, " abcd ", 2), []string{"ab", "cd"}) {
		t.Error("wrap is wrong")
	}
}
