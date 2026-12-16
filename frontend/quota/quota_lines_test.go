package quota

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestFrameRowsMatchMouseTargets(t *testing.T) {
	palette := style.Palette{style.FgBase: "#ffffff", style.Primary: "#ff0000"}
	labels := []string{"5h", "Weekly"}
	v := viewOf(sample())

	block := v.Render(palette, area(40), -1)
	if block.List == nil {
		t.Fatal("missing mouse targets")
	}

	for index, label := range labels {
		row := slices.Index(block.List.Rows, strconv.Itoa(index))
		if row < 0 {
			t.Fatalf("missing target for %q", label)
		}

		screenRow := block.List.Top + row
		if !strings.Contains(ansi.Strip(block.Lines[screenRow]), label) {
			t.Errorf("target %d points to %q, want %q", index, ansi.Strip(block.Lines[screenRow]), label)
		}

		hovered := v.Render(palette, area(40), index)
		if index != 0 && hovered.Lines[screenRow] == block.Lines[screenRow] {
			t.Errorf("hover did not highlight %q", label)
		}

		clicked := viewOf(sample())
		clicked.Click(index)

		if !clicked.Detailed() || clicked.Cursor != index {
			t.Errorf("click %q: detailed %v, cursor %d", label, clicked.Detailed(), clicked.Cursor)
		}
	}
}
