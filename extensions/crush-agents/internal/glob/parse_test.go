package glob

import "testing"

func TestParseBraceAlternatives(t *testing.T) {
	for _, input := range []string{"src/a.go", "src/b.go"} {
		if !Match("src/{a,b}.go", input, Path) {
			t.Errorf("brace pattern did not match %q", input)
		}
	}

	if Match("src/{a,b}.go", "src/c.go", Path) {
		t.Fatal("brace pattern matched an unrelated name")
	}
}
