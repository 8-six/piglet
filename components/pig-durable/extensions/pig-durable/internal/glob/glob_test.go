package glob

import "testing"

type globCase struct {
	pattern, input string
	want           bool
}

func checkGlobs(t *testing.T, opts Options, cases []globCase) {
	t.Helper()

	for _, c := range cases {
		if got := Match(c.pattern, c.input, opts); got != c.want {
			t.Errorf("Match(%q, %q) = %v", c.pattern, c.input, got)
		}
	}
}

func TestMatch_NegationPrefix(t *testing.T) {
	checkGlobs(t, Path, []globCase{
		{"!a", "a", false},
		{"!a", "b", true},
		{"!!a", "a", true},
		{"!(a)", "b", true},
		{"!(a)", "a", false},
	})
}

func TestMatchAny_StopsAtTheFirst(t *testing.T) {
	if !MatchAny([]string{"x", "a*"}, "abc", Path) || MatchAny(nil, "a", Path) {
		t.Error("MatchAny is wrong")
	}
}
