package crush

import (
	"strings"
	"testing"
)

func TestToolRowsGroupBySourceAndShowCalls(t *testing.T) {
	r := report{
		Calls: map[string]int{"read": 2},
		Prompt: prompt{tools: []tool{
			{Name: "read", Source: "builtin", Tokens: 5, Active: true},
			{Name: "grep", Tokens: 1200},
			{Name: "mcp__fs__ls", Source: "mcp", Tokens: 7, Active: true, MCP: true},
		}},
	}

	rows := toolRows(nil, r, 50)
	text := strings.Join(rows, "\n")

	for _, want := range []string{"● active  ○ inactive", "builtin ─", "mcp ─", "● read", "2 calls  5", "○ grep", "1.2K"} {
		if !strings.Contains(text, want) {
			t.Errorf("tools screen lacks %q:\n%s", want, text)
		}
	}

	if strings.Index(text, "builtin") > strings.Index(text, "mcp ─") {
		t.Errorf("sources are not sorted:\n%s", text)
	}

	if strings.Index(text, "grep") > strings.Index(text, "read") {
		t.Errorf("tools inside a source are not sorted by name:\n%s", text)
	}
}

func TestToolRowsWithoutToolsSaySo(t *testing.T) {
	if got := toolRows(nil, report{}, 50); len(got) != 1 || got[0] != "No tools." {
		t.Errorf("rows = %q", got)
	}
}

func TestToolRowsHaveOneLegendRowForTheMarks(t *testing.T) {
	r := report{Prompt: prompt{tools: []tool{{Name: "read", Active: true}, {Name: "grep"}}}}

	rows := toolRows(nil, r, 50)
	if len(rows) == 0 || rows[0] != "● active  ○ inactive" {
		t.Fatalf("first row = %q, want one legend row with both marks", rows)
	}

	for _, row := range rows[1:] {
		if strings.Contains(row, "● active") || strings.Contains(row, "○ inactive") {
			t.Errorf("legend repeated on row %q", row)
		}
	}
}
