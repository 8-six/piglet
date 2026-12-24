package agents

import (
	"slices"
	"strings"
	"testing"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/style"
)

// TestView_ModeColumnsFitTheLongestName checks that a name longer than the minimum, such as "investigate", widens the
// name column for every mode, so the roles and the descriptions start in one column.
func TestView_ModeColumnsFitTheLongestName(t *testing.T) {
	v := View{Data: Data{Modes: []Mode{
		{Name: "explore", Role: "subagent", Description: "Fast read-only search."},
		{Name: "investigate", Role: rolePrimary, Description: "Works one hard problem through."},
		{Name: modePlan, Role: rolePrimary, Description: "Plans without changing files.", Active: true},
	}}}

	v.Open()
	v.Cursor = 1

	block := v.Render(style.Palette{}, dialog.Area{W: 100, Rows: 40}, -1)
	roles, descs := map[int]bool{}, map[int]bool{}

	for _, line := range block.Lines {
		plain := ansi.Strip(line)

		fields := strings.Fields(strings.TrimLeft(plain, "│ "+icon.Cursor.String()+icon.Current.String()))
		if len(fields) == 0 || !slices.Contains([]string{"explore", "investigate", modePlan}, fields[0]) {
			continue // the headers and the note about subagents
		}

		columnsOf(plain, []string{" subagent ", " " + rolePrimary + " "}, roles)
		columnsOf(plain, []string{"Fast", "Works", "Plans"}, descs)
	}

	if len(roles) != 1 || len(descs) != 1 {
		t.Fatalf("roles start at %v and descriptions at %v, want one column each", roles, descs)
	}
}

const (
	modePlan    = "plan"
	rolePrimary = "primary"
)

// columnsOf records in seen the column where each of marks starts in plain.
func columnsOf(plain string, marks []string, seen map[int]bool) {
	for _, mark := range marks {
		if before, _, ok := strings.Cut(plain, mark); ok {
			seen[ansi.StringWidth(before)] = true
		}
	}
}
