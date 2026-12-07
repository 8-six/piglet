package worktree

import "testing"

func TestFirstLine(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"  error detail\nmore  ", "error detail"},
		{"  \n ", "fallback"},
	} {
		if got := firstLine(tc.input, "fallback"); got != tc.want {
			t.Errorf("firstLine(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}
