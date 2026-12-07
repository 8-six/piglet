package crushpermissions

import (
	"slices"
	"testing"
)

func TestCommandsSplitsALine(t *testing.T) {
	got := Commands(`git status && npm  i | grep "a b"; echo ok`)
	want := []string{"git status", "npm i", `grep "a b"`, "echo ok"}

	if !slices.Equal(got, want) {
		t.Errorf("Commands = %q, want %q", got, want)
	}
}

func TestMatch(t *testing.T) {
	tests := []struct {
		pattern, s string
		want       bool
	}{
		{"git *", "git", true},
		{"git *", "git push", true},
		{"git *", "gitk", false},
		{"*.go", "main.go", true},
		{"a?c", "abc", true},
		{"a?c", "ac", false},
		{"*", "", true},
	}

	for _, tt := range tests {
		if got := Match(tt.pattern, tt.s); got != tt.want {
			t.Errorf("Match(%q, %q) = %v", tt.pattern, tt.s, got)
		}
	}
}

func TestSubjectsReadTheToolsInput(t *testing.T) {
	if got := Subjects("read", map[string]any{"path": "/a"}); !slices.Equal(got, []string{"/a"}) {
		t.Errorf("read = %q", got)
	}

	if got := Subjects("todo", nil); !slices.Equal(got, []string{""}) {
		t.Errorf("todo = %q", got)
	}
}
