package glob

import "testing"

func TestCompile_Classes(t *testing.T) {
	checkGlobs(t, Path, []globCase{
		{"[[:digit:]]", "7", true},
		{"[[:digit:]]", "a", false},
		{"[[:upper:][:space:]]", " ", true},
		{"[[:xdigit:]]", "F", true},
		{"[]a]", "]", true},
		{`[\]]`, "]", true},
		{"[a-]", "-", true},
		{"[abc", "[abc", true},
		{"[[:nope:]]", "x", false},
	})
}
