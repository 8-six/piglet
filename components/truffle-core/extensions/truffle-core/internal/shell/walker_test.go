package shell

import (
	"strings"
	"testing"
)

func TestParse_FoldsTrimmingPipesIntoTheirStep(t *testing.T) {
	t.Parallel()

	steps := Parse("grep -r x . | head -5 | sort")
	if len(steps) != 1 || !strings.Contains(steps[0].Detail, "first 5 · sorted") {
		t.Errorf("steps = %+v", steps)
	}

	steps = Parse("for f in a b; do cat $f; done")
	if len(steps) != 2 || steps[1].Depth != 1 {
		t.Errorf("loop steps = %+v", steps)
	}
}
