package pigprune

import (
	"strings"
	"testing"
)

func TestPruneCompletions_FilterByPrefix(t *testing.T) {
	t.Parallel()

	items, err := pruneCompletions("re")
	if err != nil || len(items) != 2 {
		t.Fatalf("completions = %+v, %v", items, err)
	}

	for _, want := range []string{"now", "reload", "set", "restore", "hand", "status", "stats"} {
		if !strings.Contains(pruneDescription, want) {
			t.Errorf("description missing %q", want)
		}
	}
}
