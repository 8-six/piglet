package subagent

import (
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/mode"
)

func TestNamesJoinsWithCommas(t *testing.T) {
	got := names([]mode.Mode{{Name: "build"}, {Name: "plan"}})
	if got != "build, plan" {
		t.Fatalf("names = %q, want %q", got, "build, plan")
	}
}

func TestSummarizeKeepsTheFirstWords(t *testing.T) {
	got := summarize("one  two three four five six seven eight")
	if got != "one two three four five six" {
		t.Fatalf("summarize = %q", got)
	}
}

func TestFirstSkipsBlanks(t *testing.T) {
	if got := first(" ", "", " x "); got != "x" {
		t.Fatalf("first = %q, want x", got)
	}

	if got := first0(0, -1, 7, 9); got != 7 {
		t.Fatalf("first0 = %d, want 7", got)
	}
}

func TestPickPrefersTheCallThenTheMode(t *testing.T) {
	yes, no := true, false

	cases := []struct {
		call, fromMode *bool
		fallback, want bool
	}{
		{&no, &yes, true, false},
		{nil, &no, true, false},
		{nil, nil, true, true},
	}

	for _, c := range cases {
		if got := pick(c.call, c.fromMode, c.fallback); got != c.want {
			t.Fatalf("pick(%v, %v, %v) = %v, want %v", c.call, c.fromMode, c.fallback, got, c.want)
		}
	}
}
