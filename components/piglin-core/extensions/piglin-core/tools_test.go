package piglincore

import "testing"

func TestToolEntries_CountsCalls(t *testing.T) {
	t.Parallel()

	p := prompt{tools: []tool{{Name: "read", Active: true}, {Name: "x", Source: "ext"}}}

	if entries := toolEntries(p, map[string]int{"x": 1}); entries[1].Calls != 1 {
		t.Errorf("entries = %+v", entries)
	}
}
