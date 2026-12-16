package ctxwindow

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestContextRowsAreAligned(t *testing.T) {
	out := plain(viewOf("off").Render(style.Palette{}, area(120, 40), -1))

	var ends []int

	for line := range strings.SplitSeq(out, "\n") {
		if strings.Contains(line, "System Prompt") || strings.Contains(line, "Auto-compact buffer") {
			ends = append(ends, ansi.StringWidth(line))
		}
	}

	if len(ends) != 2 || ends[0] != ends[1] {
		t.Errorf("row widths = %v, want equal", ends)
	}
}
