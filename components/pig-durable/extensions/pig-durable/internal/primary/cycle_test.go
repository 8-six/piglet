package primary

import (
	"testing"

	"github.com/8-six/truffle/extensions/pig-durable/internal/mode"
)

func TestModeNames_PlanComesFirst(t *testing.T) {
	t.Parallel()

	const investigate, orchestrate = "investigate", "orchestrate"

	primaries := []mode.Mode{{Name: investigate}, {Name: orchestrate}, {Name: "Plan"}}

	cases := []struct{ current, want string }{
		{current: Default, want: "Plan"},
		{current: "plan", want: investigate},
		{current: investigate, want: orchestrate},
		{current: orchestrate, want: Default},
		{current: "gone", want: Default},
	}

	for _, tc := range cases {
		if got := Cycle(primaries, tc.current); got != tc.want {
			t.Errorf("Cycle(%q) = %q, want %q", tc.current, got, tc.want)
		}
	}

	if got := Cycle([]mode.Mode{{Name: "review"}}, Default); got != "review" {
		t.Errorf("Cycle without plan = %q, want review", got)
	}
}
