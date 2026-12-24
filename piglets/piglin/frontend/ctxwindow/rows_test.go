package ctxwindow

import (
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

func TestView_RowsAlignTheFigures(t *testing.T) {
	v := opened(t)
	palette := style.Palette{}

	for line, want := range map[string]int{
		v.swatchLine(palette, catSystem, "System prompt", 100, 40, markNone):                                      40,
		v.childLine(palette, Child{Label: "a very long tool name that does not fit", Tokens: 200}, 40, markFocus): 42,
	} {
		if got := ansi.StringWidth(line); got != want { // the band of a focused row has the gutter in it
			t.Errorf("%q is %d cells, want %d", ansi.Strip(line), got, want)
		}
	}

	if v.markLine(palette, "", "x", markHover) != style.Strong("  x") ||
		v.markLine(palette, "", "x", markFocus) != palette.Focus(" x", 3) {
		t.Error("marks are wrong")
	}
}
