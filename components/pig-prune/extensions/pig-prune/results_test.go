package pigprune

import (
	"strings"
	"testing"

	"github.com/8-six/piglin/extensions/pig-prune/internal/engine"
)

func TestResultRows_NamesEachCall(t *testing.T) {
	t.Parallel()

	if rows := resultRows(nil, nil); len(rows) != 1 {
		t.Errorf("empty = %q", rows)
	}

	rows := resultRows(nil, []engine.Pruned{{ID: "c1", Tool: "read", Target: "a.txt", Tokens: 12}})
	if !strings.Contains(rows[0], "read a.txt, 12 tokens  c1") {
		t.Errorf("rows = %q", rows)
	}
}
