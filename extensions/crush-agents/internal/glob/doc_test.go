package glob

import (
	"strings"
	"testing"
	"time"
)

func TestDocumentedSyntax(t *testing.T) {
	tests := []struct {
		name    string
		pattern string
		input   string
		want    bool
	}{
		{"star stays in a segment", "src/*.go", "src/a.go", true},
		{"star does not cross a slash", "src/*.go", "src/a/b.go", false},
		{"globstar crosses segments", "src/**/*.go", "src/a/b.go", true},
		{"question mark is one character", "a?c", "abc", true},
		{"question mark is not two", "a?c", "abbc", false},
		{"character class", "[ab]c", "bc", true},
		{"character class excludes others", "[ab]c", "cc", false},
		{"nested braces", "{a,b{1,2}}", "b2", true},
		{"numeric range", "f{1..3}", "f2", true},
		{"range excludes outside", "f{1..3}", "f4", false},
		{"extglob one of", "@(a|b).go", "b.go", true},
		{"extglob not", "!(a).go", "b.go", true},
		{"extglob not excludes", "!(a).go", "a.go", false},
		{"extglob one or more", "+(a)", "aaa", true},
		{"extglob zero or more", "x*(a)", "x", true},
		{"extglob zero or one", "x?(a)", "xaa", false},
		{"match is of the whole input", "a", "ab", false},
		{"leading bang negates", "!*.go", "a.txt", true},
		{"leading bang negates a match", "!*.go", "a.go", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Match(tt.pattern, tt.input, Path); got != tt.want {
				t.Errorf("Match(%q, %q) = %v, want %v", tt.pattern, tt.input, got, tt.want)
			}
		})
	}
}

func TestMatchingCostStaysPolynomial(t *testing.T) {
	input := strings.Repeat("a", 1500) + "b"
	pattern := strings.Repeat("*a", 12) + "c"

	start := time.Now()

	if Match(pattern, input, Path) {
		t.Error("pattern ending in c matched an input without one")
	}

	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("matching took %v; the cost must not blow up with the pattern", elapsed)
	}
}
