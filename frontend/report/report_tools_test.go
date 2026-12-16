package report

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestToolsLinesGroupBySourceAndShowCalls(t *testing.T) {
	tools := []Tool{
		{Name: "read", Source: "builtin", Tokens: 50, Active: true, Calls: 2},
		{Name: "grep", Tokens: 1200},
		{Name: "mcp__fs__ls", Source: "mcp", Tokens: 7, Active: true},
	}

	text := ansiPlain(strings.Join(toolsLines(style.Palette{}, tools, 50), "\n"))

	wants := []string{"● active  ○ inactive", "builtin ─", "mcp ─", "● read", "2 calls  50", "○ grep", "1.2k"}
	for _, want := range wants {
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

func TestToolsLinesWithoutToolsSaySo(t *testing.T) {
	rows := toolsLines(style.Palette{}, nil, 50)
	if len(rows) != 1 || rows[0] != "No tools." {
		t.Errorf("rows = %q", rows)
	}
}

func TestToolsLinesHaveOneLegendRowForTheMarks(t *testing.T) {
	rows := toolsLines(style.Palette{}, []Tool{{Name: "read", Active: true}, {Name: "grep"}}, 50)
	if len(rows) == 0 || ansiPlain(rows[0]) != "● active  ○ inactive" {
		t.Fatalf("first row = %q, want one legend row with both marks", rows)
	}

	for _, row := range rows[1:] {
		if strings.Contains(ansiPlain(row), "● active") || strings.Contains(ansiPlain(row), "○ inactive") {
			t.Errorf("legend repeated on row %q", row)
		}
	}
}
