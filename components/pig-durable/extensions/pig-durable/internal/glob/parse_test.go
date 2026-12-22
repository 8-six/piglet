package glob

import "testing"

func TestCompile_Extglob(t *testing.T) {
	checkGlobs(t, Path, []globCase{
		{"@(a|b)", "b", true},
		{"a?(b)c", "ac", true},
		{"a+(b)c", "abbbc", true},
		{"a+(b)c", "ac", false},
		{"a*(b)c", "ac", true},
		{"x.!(js)", "x.go", true},
		{"x.!(js)", "x.js", false},
		{`a\*b`, "a*b", true},
		{`a\*b`, "axb", false},
		{"@(a", "@(a", true},
	})
}
