package agents

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/style"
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

// TestModeColumnsFitTheLongestName checks that a name longer than the minimum, such as "investigate", widens the
// name column for every mode, so the roles and the descriptions start in one column.
func TestModeColumnsFitTheLongestName(t *testing.T) {
	v := View{Data: Data{Modes: []Mode{
		{Name: "explore", Role: "subagent", Description: "Fast read-only search."},
		{Name: "investigate", Role: "primary", Description: "Works one hard problem through."},
		{Name: "plan", Role: "primary", Description: "Plans without changing files.", Active: true},
	}}}

	page := v.listLines(style.Palette{}, 78, -1)
	roles, descs := map[int]bool{}, map[int]bool{}

	for _, line := range page.lines {
		plain := ansi.Strip(line)

		fields := strings.Fields(strings.TrimLeft(plain, " "+style.ListCursor))
		if len(fields) == 0 || !slices.Contains([]string{"explore", "investigate", "plan"}, fields[0]) {
			continue // the headers and the note about subagents
		}

		for _, role := range []string{"subagent", "primary"} {
			if before, _, ok := strings.Cut(plain, " "+role+" "); ok {
				roles[ansi.StringWidth(before)] = true
			}
		}

		for _, desc := range []string{"Fast", "Works", "Plans"} {
			if before, _, ok := strings.Cut(plain, desc); ok {
				descs[ansi.StringWidth(before)] = true
			}
		}
	}

	if len(roles) != 1 || len(descs) != 1 {
		t.Fatalf("roles start at %v and descriptions at %v, want one column each", roles, descs)
	}
}
