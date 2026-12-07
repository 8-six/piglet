package shell

import (
	"slices"
	"testing"
)

func TestSedView(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
		ok   bool
	}{
		{"range", []string{"-n", "10,20p", "a.go"}, "a.go:10-20", true},
		{"one line", []string{"-n", "5p", "a.go"}, "a.go:5", true},
		{"to the end", []string{"-n", "5,$p", "a.go"}, "a.go:5-end", true},
		{"not quiet", []string{"10,20p", "a.go"}, "", false},
		{"substitution", []string{"-n", "s/a/b/p", "a.go"}, "", false},
		{"in place", []string{"-i", "-n", "1p", "a.go"}, "", false},
		{"two files", []string{"-n", "1p", "a", "b"}, "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := sedView(tt.args)
			if got != tt.want || ok != tt.ok {
				t.Errorf("sedView(%q) = %q, %v; want %q, %v", tt.args, got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestGrepStep(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"pattern only", []string{"grep", "foo"}, `"foo"`},
		{"where", []string{"grep", "-rn", "foo", "src", "pkg"}, `"foo" in src, pkg`},
		{"include glob", []string{"grep", "foo", "--include=*.go", "."}, `"foo" in *.go, .`},
		{"rg glob", []string{"rg", "-g", "*.md", "foo"}, `"foo" in *.md`},
		{"explicit pattern", []string{"grep", "-e", "a b", "f"}, `"a b" in f`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := grepStep(tt.args)
			if got.Kind != KindGrep || got.Detail != tt.want {
				t.Errorf("grepStep(%q) = %s %q, want Grep %q", tt.args, got.Kind, got.Detail, tt.want)
			}
		})
	}
}

func TestOperands(t *testing.T) {
	tests := []struct {
		args []string
		want []string
	}{
		{[]string{"-n", "5", "a.go", "b.go"}, []string{"a.go", "b.go"}},
		{[]string{"-rn", "x"}, []string{"x"}},
		{[]string{"-c", "3"}, nil},
	}

	for _, tt := range tests {
		if got := operands(tt.args); !slices.Equal(got, tt.want) {
			t.Errorf("operands(%q) = %q, want %q", tt.args, got, tt.want)
		}
	}

	if got := firstOperand([]string{"-v", "x", "y"}); got != "x" {
		t.Errorf("firstOperand = %q, want x", got)
	}

	if got := firstOperand([]string{"-v"}); got != "" {
		t.Errorf("firstOperand without operands = %q", got)
	}
}

func TestLineCount(t *testing.T) {
	tests := []struct {
		content string
		want    string
	}{
		{"", "0 lines"},
		{"a", "1 line"},
		{"a\nb", "2 lines"},
		{"a\nb\nc\n", "4 lines"},
	}

	for _, tt := range tests {
		if got := lineCount(tt.content); got != tt.want {
			t.Errorf("lineCount(%q) = %q, want %q", tt.content, got, tt.want)
		}
	}
}

func TestQuoteAndIsNum(t *testing.T) {
	if got := quote("x"); got != `"x"` {
		t.Errorf("quote = %s", got)
	}

	for s, want := range map[string]bool{"12": true, "": false, "1a": false, "-3": true, "$": false} {
		if got := isNum(s); got != want {
			t.Errorf("isNum(%q) = %v, want %v", s, got, want)
		}
	}
}
