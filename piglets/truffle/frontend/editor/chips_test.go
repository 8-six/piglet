package editor

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/style"
)

func TestChips_OnePerPasteMarker(t *testing.T) {
	got := Chips("a [paste #1 +3 lines] b [paste #2 40 chars] [paste x]")
	if !slices.Equal(got, []string{"paste #1", "paste #2"}) {
		t.Errorf("chips = %v", got)
	}

	if TextRow("[paste #1]") != 1 || TextRow("x") != 0 {
		t.Error("the chip row count is wrong")
	}
}

func TestFitChips_CountsTheRest(t *testing.T) {
	labels := []string{"paste #1", "paste #2", "paste #3"}

	shown, more := FitChips(labels, 25)
	if len(shown) != 1 || more != 2 {
		t.Errorf("shown = %v, more %d", shown, more)
	}

	row := ansi.Strip(ChipRow(style.Palette{}, labels, 25))
	if !strings.Contains(row, "paste #1") || !strings.Contains(row, "2 more") || ansi.StringWidth(row) > 25 {
		t.Errorf("row = %q", row)
	}
}
