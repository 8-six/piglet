package chat

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

const patch = "--- a\n+++ b\n@@ -1,2 +1,2 @@\n \n same\n-old\n+new\n\\ No newline\n@@ -10 +10 @@\n+more\n \n@@ bad"

func TestParsePatch_NumbersRowsAndMarksGaps(t *testing.T) {
	rows := parsePatch(patch)
	got := make([]string, len(rows))

	for i, r := range rows {
		r.cells = 2
		got[i] = ansi.Strip(r.paint(style.Palette{}, 13))
	}

	want := " 2   same| 3 - old     | 3 + new     |   …|10 + more    "
	if strings.Join(got, "|") != want {
		t.Errorf("rows = %q", strings.Join(got, "|"))
	}
}

func TestMixDiff_CutsLongDiffsUntilExpanded(t *testing.T) {
	c := Chat{toolRows: 1}
	card := fe.ToolCard{Status: fe.ToolDone, Diff: &fe.Diff{Text: patch}}

	rows := c.mixDiff("a", card, 40)
	if len(rows) != 3 || rows[2].kind != diffHint {
		t.Errorf("cut = %+v", rows)
	}

	card.Expanded = true
	if got := c.mixDiff("a", card, 40); len(got) != 5 {
		t.Errorf("expanded = %d rows", len(got))
	}

	card.Status = fe.ToolRunning
	if c.mixDiff("a", card, 40) != nil {
		t.Error("a running call has a diff")
	}
}
