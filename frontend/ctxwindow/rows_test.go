package ctxwindow

import (
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/style"
)

func TestView_RowsAlignTheFigures(t *testing.T) {
	v := opened(t)
	palette := style.Palette{}

	for _, line := range []string{
		v.swatchLine(palette, catSystem, "System prompt", 100, 40, markNone),
		v.childLine(palette, Child{Label: "a very long tool name that does not fit", Tokens: 200}, 40, markFocus),
	} {
		if got := ansi.StringWidth(line); got != 40 {
			t.Errorf("%q is %d cells", ansi.Strip(line), got)
		}
	}

	if v.markLine(palette, "x", markHover) != "x" || v.markLine(palette, "x", markFocus) != "\x1b[7mx\x1b[27m" {
		t.Error("marks are wrong")
	}
}
