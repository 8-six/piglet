package shell

import (
	"testing"
)

func TestParse_ReadsStepsAndGivesUpOnBadInput(t *testing.T) {
	t.Parallel()

	steps := Parse("cd a && go test ./...")
	if len(steps) != 2 || steps[0].Kind != KindDir || steps[1].Kind != KindRun || steps[1].Op != "&&" {
		t.Errorf("steps = %+v", steps)
	}

	if got := Parse("echo 'open"); got != nil {
		t.Errorf("steps of a broken command = %+v", got)
	}
}
