package ccsession

import (
	"strings"
	"testing"
)

func TestProjectPathToHash_SanitizesAndTruncates(t *testing.T) {
	for in, want := range map[string]string{"/home/u/my.app": "-home-u-my-app", "/é😀": "----"} {
		if got := ProjectPathToHash(in); got != want {
			t.Errorf("hash(%q) = %q, want %q", in, got, want)
		}
	}

	long := "/" + strings.Repeat("a", 300)
	a, b := ProjectPathToHash(long), ProjectPathToHash(long+"b")

	if a[:200] != b[:200] || a == b || a[200] != '-' || len(a) > 208 {
		t.Errorf("long hashes = %q, %q", a[190:], b[190:])
	}
}

func TestClaudeDir_Precedence(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", "/env")
	t.Setenv("HOME", "/home/u")

	if ClaudeDir("/o") != "/o" || ClaudeDir("") != "/env" {
		t.Error("override or env ignored")
	}

	t.Setenv("CLAUDE_CONFIG_DIR", "")

	if got := ClaudeDir(""); got != "/home/u/.claude" {
		t.Errorf("default = %q", got)
	}
}
