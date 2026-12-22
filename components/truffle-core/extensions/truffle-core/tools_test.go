package trufflecore

import (
	"strings"
	"testing"
)

func TestToolRows_GroupsBySource(t *testing.T) {
	t.Parallel()

	p := prompt{tools: []tool{{Name: "read", Active: true}, {Name: "x", Source: "ext"}}}

	got := strings.Join(toolRows(nil, report{Prompt: p, Calls: map[string]int{"read": 2}}, 60), "\n")
	if !strings.Contains(got, "builtin") || !strings.Contains(got, "ext") || !strings.Contains(got, "2 calls") {
		t.Errorf("rows = %s", got)
	}

	if entries := toolEntries(p, map[string]int{"x": 1}); entries[1].Calls != 1 {
		t.Errorf("entries = %+v", entries)
	}
}
