package agents

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestRunRowsAlignColumns(t *testing.T) {
	palette := style.Palette{
		style.Success: "#101010", style.Error: "#202020", style.Info: "#303030", style.Warning: "#404040",
		style.Text: "#505050", style.TextMuted: "#606060", style.TextSubtle: "#707070",
	}
	now := time.Unix(1_800_000_000, 0)
	v := View{Now: now, Data: Data{
		Mode: "plan",
		Runs: []Run{
			{
				ID: "explore-2", Description: "find the parser", Status: Running,
				Started: now.Add(-time.Minute).UnixMilli(), Tokens: 12300,
			},
			{ID: "general-1", Description: "fix tests", Status: Done, Started: now.Add(-time.Minute).UnixMilli()},
			{ID: "review-1", Description: "review prune docs", Status: Failed, Started: now.Add(-time.Minute).UnixMilli()},
		},
	}}

	page := v.listLines(palette, 78, -1)
	positions := map[string]int{}

	for _, line := range page.lines {
		plain := ansi.Strip(line)
		for _, status := range []string{"running", "done", "failed"} {
			if before, _, ok := strings.Cut(plain, status); ok {
				positions[status] = ansi.StringWidth(before)
			}
		}
	}

	for _, status := range []string{"done", "failed"} {
		if positions[status] != positions["running"] {
			t.Fatalf("%s starts at %d, running at %d", status, positions[status], positions["running"])
		}
	}

	row := v.runRow(palette, v.Data.Runs[0], 76, idMin+1)
	spec := style.Status(Running)

	if !strings.Contains(ansi.Strip(row), spec.Glyph+" explore-2") {
		t.Fatalf("run row lacks status glyph: %q", ansi.Strip(row))
	}
}
